// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"xorm.io/xorm"
)

func templateTestUser(id int64) *user.User {
	return &user.User{ID: id, Username: fmt.Sprintf("template-test-user-%d", id)}
}

func createTemplateSourceProject(t *testing.T, s *xorm.Session, u *user.User, suffix string) *Project {
	t.Helper()
	source := &Project{
		Title:       "Template Source " + suffix,
		Description: "<p>Source project description</p>",
		HexColor:    "abcdef",
	}
	require.NoError(t, CreateProject(s, source, u, false, false))
	require.NoError(t, CreateDefaultViewsForProject(s, source, u, true, true))

	label := &Label{
		Title:    "Template Source Label " + suffix,
		HexColor: "112233",
	}
	require.NoError(t, label.Create(s, u))

	task := &Task{
		ProjectID:   source.ID,
		Title:       "Template Source Task " + suffix,
		Description: "A task carrying the source label.",
	}
	require.NoError(t, task.Create(s, u))
	require.NoError(t, task.SetLabelsByTitle(s, u, []string{label.Title}))
	return source
}

func assertInstantiatedProjectStructure(t *testing.T, s *xorm.Session, project *Project, source *Project, labelTitle string) {
	t.Helper()
	require.NotZero(t, project.ID)
	require.NotEqual(t, source.ID, project.ID)
	require.Len(t, project.Views, 4)

	views, err := getViewsForProject(s, project.ID)
	require.NoError(t, err)
	require.Len(t, views, 4)

	viewIDs := make([]int64, 0, len(views))
	var kanban *ProjectView
	for _, view := range views {
		viewIDs = append(viewIDs, view.ID)
		if view.ViewKind == ProjectViewKindKanban {
			kanban = view
		}
	}
	require.NotNil(t, kanban)

	bucketCount, err := s.In("project_view_id", viewIDs).Count(&Bucket{})
	require.NoError(t, err)
	assert.EqualValues(t, 3, bucketCount, "default kanban columns must be copied")
	require.NotZero(t, kanban.DefaultBucketID)
	require.NotZero(t, kanban.DoneBucketID)

	defaultBucket, err := getBucketByID(s, kanban.DefaultBucketID)
	require.NoError(t, err)
	assert.Equal(t, "To-Do", defaultBucket.Title)
	doneBucket, err := getBucketByID(s, kanban.DoneBucketID)
	require.NoError(t, err)
	assert.Equal(t, "Done", doneBucket.Title)

	sourceBuckets := []*Bucket{}
	require.NoError(t, s.Where("project_view_id IN (SELECT id FROM project_views WHERE project_id = ?)", source.ID).Find(&sourceBuckets))
	sourceBucketIDs := make(map[int64]struct{}, len(sourceBuckets))
	for _, bucket := range sourceBuckets {
		sourceBucketIDs[bucket.ID] = struct{}{}
	}
	copiedBuckets := []*Bucket{}
	require.NoError(t, s.In("project_view_id", viewIDs).Find(&copiedBuckets))
	for _, bucket := range copiedBuckets {
		_, isSource := sourceBucketIDs[bucket.ID]
		assert.False(t, isSource, "copied bucket must have a fresh id")
	}

	labelCount, err := s.Where("title = ?", labelTitle).Count(&Label{})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, labelCount, int64(1))
}

func isTemplateTestLockError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") || strings.Contains(message, "database table is locked")
}

func instantiateTemplateForTestWithRetry(t *testing.T, templateID int64, userID int64, title string) *instantiationResultHolder {
	t.Helper()
	var lastErr error
	for attempt := 0; attempt < 12; attempt++ {
		s := db.NewSession()
		u := templateTestUser(userID)
		tpl, err := GetProjectTemplateByID(s, templateID)
		if err != nil {
			_ = s.Close()
			return &instantiationResultHolder{err: err}
		}
		request := &ProjectTemplateInstantiation{Title: title}
		project, labels, err := InstantiateProjectTemplate(s, tpl, request, u)
		if err == nil {
			err = s.Commit()
		}
		if err != nil {
			_ = s.Rollback()
		}
		_ = s.Close()
		if err == nil {
			return &instantiationResultHolder{project: project, labels: labels}
		}
		lastErr = err
		if !isTemplateTestLockError(err) {
			return &instantiationResultHolder{err: err}
		}
		time.Sleep(time.Duration(20*(attempt+1)) * time.Millisecond)
	}
	return &instantiationResultHolder{err: lastErr}
}

type instantiationResultHolder struct {
	project *Project
	labels  []*Label
	err     error
}

func TestProjectTemplateLifecycleAndConcurrentInstantiation(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	u1 := templateTestUser(1)
	u2 := templateTestUser(2)

	setup := db.NewSession()
	defer setup.Close()
	source := createTemplateSourceProject(t, setup, u1, suffix)
	sourceLabelTitle := "Template Source Label " + suffix

	capture := &ProjectTemplateFromProject{
		ProjectID:   source.ID,
		Title:       "Project Template " + suffix,
		Description: "Captured from a fully configured project.",
	}
	canCapture, err := capture.CanCreate(setup, u1)
	require.NoError(t, err)
	assert.True(t, canCapture)
	require.NoError(t, capture.Create(setup, u1))
	template := capture.Template
	require.NotZero(t, template.ID)
	require.Equal(t, source.ID, template.SourceProjectID)
	require.Len(t, template.Snapshot.Views, 4)
	require.Len(t, template.Snapshot.Labels, 1)
	require.Equal(t, ProjectTemplateSnapshotVersion, template.Snapshot.Version)
	require.NoError(t, setup.Commit())

	t.Run("permissions", func(t *testing.T) {
		s := db.NewReadSession()
		defer s.Close()

		reader := &ProjectTemplate{ID: template.ID}
		canRead, maxPermission, err := reader.CanRead(s, u2)
		require.NoError(t, err)
		assert.True(t, canRead)
		assert.Equal(t, int(PermissionRead), maxPermission)

		ownerReader := &ProjectTemplate{ID: template.ID}
		_, ownerMax, err := ownerReader.CanRead(s, u1)
		require.NoError(t, err)
		assert.Equal(t, int(PermissionAdmin), ownerMax)

		canUpdateOther, err := (&ProjectTemplate{ID: template.ID}).CanUpdate(s, u2)
		require.NoError(t, err)
		assert.False(t, canUpdateOther)
		canDeleteOther, err := (&ProjectTemplate{ID: template.ID}).CanDelete(s, u2)
		require.NoError(t, err)
		assert.False(t, canDeleteOther)

		canUpdateOwner, err := (&ProjectTemplate{ID: template.ID}).CanUpdate(s, u1)
		require.NoError(t, err)
		assert.True(t, canUpdateOwner)
		canDeleteOwner, err := (&ProjectTemplate{ID: template.ID}).CanDelete(s, u1)
		require.NoError(t, err)
		assert.True(t, canDeleteOwner)

		missing := &ProjectTemplate{ID: 99_999_999}
		_, _, err = missing.CanRead(s, u1)
		require.True(t, IsErrProjectTemplateDoesNotExist(err))
	})

	update := db.NewSession()
	defer update.Close()
	updated := &ProjectTemplate{
		ID:          template.ID,
		Title:       "Updated Project Template " + suffix,
		Description: "Edited template description.",
		Snapshot:    template.Snapshot,
	}
	canUpdate, err := updated.CanUpdate(update, u1)
	require.NoError(t, err)
	assert.True(t, canUpdate)
	require.NoError(t, updated.Update(update, u1))
	require.NoError(t, update.Commit())

	type instantiationResult struct {
		project *Project
		labels  []*Label
		err     error
	}

	var wg sync.WaitGroup
	results := make(chan instantiationResult, 2)
	started := time.Now()
	for _, userID := range []int64{1, 2} {
		wg.Add(1)
		go func(userID int64) {
			defer wg.Done()
			result := instantiateTemplateForTestWithRetry(
				t,
				template.ID,
				userID,
				fmt.Sprintf("Concurrent Template Project %d %s", userID, suffix),
			)
			results <- instantiationResult{project: result.project, labels: result.labels, err: result.err}
		}(userID)
	}
	wg.Wait()
	close(results)
	concurrentElapsed := time.Since(started)

	createdProjects := make([]*Project, 0, 2)
	for result := range results {
		require.NoError(t, result.err)
		require.Len(t, result.labels, 1)
		createdProjects = append(createdProjects, result.project)
	}
	require.Len(t, createdProjects, 2)
	assert.Less(t, concurrentElapsed, 2*time.Second, "two concurrent instantiations must complete within the performance budget")
	assert.NotEqual(t, createdProjects[0].ID, createdProjects[1].ID)
	projectsByOwner := make(map[int64]*Project, 2)
	for _, project := range createdProjects {
		projectsByOwner[project.OwnerID] = project
	}
	require.Len(t, projectsByOwner, 2)
	assert.NotNil(t, projectsByOwner[1], "user 1 must receive an independent project")
	assert.NotNil(t, projectsByOwner[2], "user 2 must receive an independent project")
	assert.NotEqual(t, projectsByOwner[1].ID, projectsByOwner[2].ID)

	verify := db.NewReadSession()
	defer verify.Close()
	for _, project := range createdProjects {
		assertInstantiatedProjectStructure(t, verify, project, source, sourceLabelTitle)
	}

	timedStart := time.Now()
	timedSession := db.NewSession()
	timedTemplate, err := GetProjectTemplateByID(timedSession, template.ID)
	require.NoError(t, err)
	timedProject, _, err := InstantiateProjectTemplate(timedSession, timedTemplate, &ProjectTemplateInstantiation{
		Title: "Timed Template Project " + suffix,
	}, u1)
	require.NoError(t, err)
	require.NoError(t, timedSession.Commit())
	timedSession.Close()
	assert.Less(t, time.Since(timedStart), 2*time.Second)
	assertInstantiatedProjectStructure(t, verify, timedProject, source, sourceLabelTitle)

	deleteSession := db.NewSession()
	defer deleteSession.Close()
	deleting := &ProjectTemplate{ID: template.ID}
	canDelete, err := deleting.CanDelete(deleteSession, u1)
	require.NoError(t, err)
	assert.True(t, canDelete)
	require.NoError(t, deleting.Delete(deleteSession, u1))
	require.NoError(t, deleteSession.Commit())

	missingSession := db.NewReadSession()
	defer missingSession.Close()
	_, err = GetProjectTemplateByID(missingSession, template.ID)
	require.True(t, IsErrProjectTemplateDoesNotExist(err))

	for _, project := range append(createdProjects, timedProject) {
		exists, err := missingSession.ID(project.ID).Exist(&Project{})
		require.NoError(t, err)
		assert.True(t, exists, "deleting the template must not delete an instantiated project")
		views, err := getViewsForProject(missingSession, project.ID)
		require.NoError(t, err)
		assert.Len(t, views, 4, "deleting the template must not remove copied views")
	}
}

func TestTaskTemplateInstantiationAndDeletion(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	u1 := templateTestUser(1)
	u2 := templateTestUser(2)

	s := db.NewSession()
	defer s.Close()
	template := &TaskTemplate{
		Title:       "Task Template " + suffix,
		Description: "1. Reproduce\n2. Fix\n3. Verify",
		Labels: []TaskTemplateLabel{
			{Title: "template-bug-" + suffix, HexColor: "ff0000"},
			{Title: "template-urgent-" + suffix, HexColor: "00ff00"},
		},
	}
	canCreate, err := template.CanCreate(s, u1)
	require.NoError(t, err)
	assert.True(t, canCreate)
	require.NoError(t, template.Create(s, u1))
	require.NoError(t, s.Commit())

	readSession := db.NewReadSession()
	defer readSession.Close()
	reader := &TaskTemplate{ID: template.ID}
	canRead, maxPermission, err := reader.CanRead(readSession, u2)
	require.NoError(t, err)
	assert.True(t, canRead)
	assert.Equal(t, int(PermissionRead), maxPermission)

	canUpdate, err := (&TaskTemplate{ID: template.ID}).CanUpdate(readSession, u2)
	require.NoError(t, err)
	assert.False(t, canUpdate)
	canDelete, err := (&TaskTemplate{ID: template.ID}).CanDelete(readSession, u2)
	require.NoError(t, err)
	assert.False(t, canDelete)

	ownerCanUpdate, err := (&TaskTemplate{ID: template.ID}).CanUpdate(readSession, u1)
	require.NoError(t, err)
	assert.True(t, ownerCanUpdate)

	denied := &TaskTemplateInstantiation{TemplateID: template.ID, ProjectID: 1}
	canCreateTask, err := denied.CanCreate(readSession, u2)
	require.NoError(t, err)
	assert.False(t, canCreateTask, "user2 has no write access to fixture project 1")

	createSession := db.NewSession()
	defer createSession.Close()
	tpl, err := GetTaskTemplateByID(createSession, template.ID)
	require.NoError(t, err)
	task, err := InstantiateTaskTemplate(createSession, tpl, &TaskTemplateInstantiation{ProjectID: 1}, u1)
	require.NoError(t, err)
	require.NoError(t, createSession.Commit())

	assert.Equal(t, template.Title, task.Title)
	assert.Equal(t, template.Description, task.Description)
	require.Len(t, task.Labels, 2)
	labelsByTitle := make(map[string]bool, len(task.Labels))
	for _, label := range task.Labels {
		labelsByTitle[label.Title] = true
	}
	assert.True(t, labelsByTitle["template-bug-"+suffix])
	assert.True(t, labelsByTitle["template-urgent-"+suffix])

	deleteSession := db.NewSession()
	defer deleteSession.Close()
	require.NoError(t, (&TaskTemplate{ID: template.ID}).Delete(deleteSession, u1))
	require.NoError(t, deleteSession.Commit())

	verifySession := db.NewReadSession()
	defer verifySession.Close()
	_, err = GetTaskTemplateByID(verifySession, template.ID)
	require.True(t, IsErrTaskTemplateDoesNotExist(err))

	taskExists, err := verifySession.ID(task.ID).Exist(&Task{})
	require.NoError(t, err)
	assert.True(t, taskExists)
	labelLinks, err := verifySession.Where("task_id = ?", task.ID).Count(&LabelTask{})
	require.NoError(t, err)
	assert.EqualValues(t, 2, labelLinks, "deleting the task template must not remove labels from the created task")
}
