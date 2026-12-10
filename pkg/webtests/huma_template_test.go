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

package webtests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type templateHTTPView struct {
	Title    string `json:"title"`
	ViewKind string `json:"view_kind"`
}

type templateHTMLLabel struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type projectTemplateHTTP struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Snapshot struct {
		Views  []templateHTTPView  `json:"views"`
		Labels []templateHTMLLabel `json:"labels"`
	} `json:"snapshot"`
}

type projectTemplateFromProjectHTTP struct {
	Title    string              `json:"title"`
	Template projectTemplateHTTP `json:"template"`
}

type projectTemplatePageHTTP struct {
	Items []projectTemplateHTTP `json:"items"`
	Total int64                 `json:"total"`
}

type projectInstantiationHTTP struct {
	Project struct {
		ID    int64             `json:"id"`
		Title string            `json:"title"`
		Views []json.RawMessage `json:"views"`
	} `json:"project"`
	Labels []templateHTMLLabel `json:"labels"`
}

type taskTemplateHTTP struct {
	ID          int64               `json:"id"`
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Labels      []templateHTMLLabel `json:"labels"`
}

type taskInstantiationHTTP struct {
	Task struct {
		ID          int64               `json:"id"`
		Title       string              `json:"title"`
		Description string              `json:"description"`
		Labels      []templateHTMLLabel `json:"labels"`
	} `json:"task"`
}

func TestHumaTemplates(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)

	tokenUser1 := humaTokenFor(t, &testuser1)
	tokenUser2 := humaTokenFor(t, &testuser2)

	t.Run("capture project through v2", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/project-templates",
			`{"title":"HTTP Project Template","description":"Captured by the v2 test"}`, tokenUser1, "")
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

		var captured projectTemplateFromProjectHTTP
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &captured))
		require.NotZero(t, captured.Template.ID)
		assert.Equal(t, "HTTP Project Template", captured.Title)
		// Fixture project 1 has the four default views plus one filtered list.
		assert.Len(t, captured.Template.Snapshot.Views, 5)
		assert.NotEmpty(t, captured.Template.Snapshot.Labels)
	})

	var templateID int64
	t.Run("list and read are available to another user", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/project-templates?per_page=100", "", tokenUser2, "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var page projectTemplatePageHTTP
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
		for _, item := range page.Items {
			if item.Title == "HTTP Project Template" {
				templateID = item.ID
				break
			}
		}
		require.NotZero(t, templateID, "user2 should see the shared template")

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/project-templates/"+itoa(templateID), "", tokenUser2, "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"max_permission":0`)
	})

	t.Run("only owner can update or delete", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPut, "/api/v2/project-templates/"+itoa(templateID),
			`{"title":"Hijacked template"}`, tokenUser2, "")
		require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())

		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/project-templates/"+itoa(templateID), "", tokenUser2, "")
		require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())
	})

	var user2ProjectID int64
	t.Run("another user instantiates the same template", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/project-templates/"+itoa(templateID)+"/instantiate",
			`{"title":"HTTP User2 Project"}`, tokenUser2, "")
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

		var created projectInstantiationHTTP
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
		require.NotZero(t, created.Project.ID)
		assert.Equal(t, "HTTP User2 Project", created.Project.Title)
		assert.Len(t, created.Project.Views, 5)
		assert.NotEmpty(t, created.Labels)
		user2ProjectID = created.Project.ID
	})

	t.Run("concurrent users get independent projects", func(t *testing.T) {
		var wg sync.WaitGroup
		records := make(chan *httptest.ResponseRecorder, 2)
		tokens := []string{tokenUser1, tokenUser2}
		suffixes := []string{"user1", "user2"}
		for i, token := range tokens {
			wg.Add(1)
			go func(token string, suffix string) {
				defer wg.Done()
				body := `{"title":"HTTP Concurrent Project ` + suffix + `"}`
				records <- humaRequest(t, e, http.MethodPost,
					"/api/v2/project-templates/"+itoa(templateID)+"/instantiate", body, token, "")
			}(token, suffixes[i])
		}
		wg.Wait()
		close(records)

		ids := map[int64]struct{}{}
		for rec := range records {
			require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
			var created projectInstantiationHTTP
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
			require.NotZero(t, created.Project.ID)
			ids[created.Project.ID] = struct{}{}
		}
		assert.Len(t, ids, 2, "concurrent instantiations must return distinct projects")
	})

	t.Run("task templates prefill title description and labels", func(t *testing.T) {
		createBody := `{
			"title":"HTTP Task Template",
			"description":"Prefilled task description",
			"labels":[{"title":"http-template-bug","hex_color":"aabbcc"}]
		}`
		rec := humaRequest(t, e, http.MethodPost, "/api/v2/task-templates", createBody, tokenUser1, "")
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

		var taskTemplate taskTemplateHTTP
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &taskTemplate))
		require.NotZero(t, taskTemplate.ID)
		require.Len(t, taskTemplate.Labels, 1)

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/task-templates/"+itoa(taskTemplate.ID)+"/tasks",
			`{"project_id":1}`, tokenUser1, "")
		require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

		var createdTask taskInstantiationHTTP
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &createdTask))
		assert.Equal(t, "HTTP Task Template", createdTask.Task.Title)
		assert.Equal(t, "Prefilled task description", createdTask.Task.Description)
		require.Len(t, createdTask.Task.Labels, 1)
		assert.Equal(t, "http-template-bug", createdTask.Task.Labels[0].Title)

		rec = humaRequest(t, e, http.MethodPost, "/api/v2/task-templates/"+itoa(taskTemplate.ID)+"/tasks",
			`{"project_id":1}`, tokenUser2, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "user2 lacks write access to project 1; body: %s", rec.Body.String())

		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/task-templates/"+itoa(taskTemplate.ID), "", tokenUser2, "")
		assert.Equal(t, http.StatusForbidden, rec.Code)
		rec = humaRequest(t, e, http.MethodDelete, "/api/v2/task-templates/"+itoa(taskTemplate.ID), "", tokenUser1, "")
		assert.Equal(t, http.StatusNoContent, rec.Code)

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/tasks/"+itoa(createdTask.Task.ID), "", tokenUser1, "")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"http-template-bug"`)
	})

	t.Run("deleting project template leaves created project intact", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodDelete, "/api/v2/project-templates/"+itoa(templateID), "", tokenUser1, "")
		require.Equal(t, http.StatusNoContent, rec.Code)

		rec = humaRequest(t, e, http.MethodGet, "/api/v2/project-templates/"+itoa(templateID), "", tokenUser1, "")
		assert.Equal(t, http.StatusNotFound, rec.Code)

		s := db.NewSession()
		defer s.Close()
		count, err := s.ID(user2ProjectID).Count(&models.Project{})
		require.NoError(t, err)
		assert.EqualValues(t, 1, count)
	})
}

func itoa(id int64) string {
	return fmt.Sprintf("%d", id)
}
