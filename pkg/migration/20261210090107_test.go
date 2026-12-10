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

package migration

import (
	"slices"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/require"
	"src.techknowlogick.com/xormigrate"
)

func TestProjectTaskTemplatesMigration20261210090107(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)

	idx := slices.IndexFunc(migrations, func(m *xormigrate.Migration) bool {
		return m.ID == "20261210090107"
	})
	require.NotEqual(t, -1, idx)

	require.NoError(t, migrations[idx].Migrate(x))

	projectTemplateExists, err := x.IsTableExist("project_templates")
	require.NoError(t, err)
	require.True(t, projectTemplateExists)
	taskTemplateExists, err := x.IsTableExist("task_templates")
	require.NoError(t, err)
	require.True(t, taskTemplateExists)

	projectTemplate := &models.ProjectTemplate{
		Title: "Migration project template",
		Snapshot: models.ProjectTemplateSnapshot{
			Version: models.ProjectTemplateSnapshotVersion,
			Project: models.ProjectTemplateProject{Title: "Snapshot project"},
			Views:   []models.ProjectTemplateView{},
			Labels:  []models.ProjectTemplateLabel{},
		},
	}
	_, err = x.Insert(projectTemplate)
	require.NoError(t, err)

	taskTemplate := &models.TaskTemplate{
		Title:  "Migration task template",
		Labels: []models.TaskTemplateLabel{{Title: "bug"}},
	}
	_, err = x.Insert(taskTemplate)
	require.NoError(t, err)

	var loadedProject models.ProjectTemplate
	has, err := x.ID(projectTemplate.ID).Get(&loadedProject)
	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, "Snapshot project", loadedProject.Snapshot.Project.Title)

	var loadedTask models.TaskTemplate
	has, err = x.ID(taskTemplate.ID).Get(&loadedTask)
	require.NoError(t, err)
	require.True(t, has)
	require.Len(t, loadedTask.Labels, 1)
	require.Equal(t, "bug", loadedTask.Labels[0].Title)

	require.NoError(t, migrations[idx].Rollback(x))

	projectTemplateExists, err = x.IsTableExist("project_templates")
	require.NoError(t, err)
	require.False(t, projectTemplateExists)
	taskTemplateExists, err = x.IsTableExist("task_templates")
	require.NoError(t, err)
	require.False(t, taskTemplateExists)
}
