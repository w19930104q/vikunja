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
	"bytes"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type taskExportJSONDocument struct {
	SchemaVersion int `json:"schema_version"`
	Projects      []struct {
		ID          int64  `json:"id"`
		Title       string `json:"title"`
		Identifier  string `json:"identifier"`
		Description string `json:"description"`
	} `json:"projects"`
	Tasks []taskExportJSONTask `json:"tasks"`
}

type taskExportJSONTask struct {
	TaskID            int64                  `json:"task_id"`
	ProjectID         int64                  `json:"project_id"`
	ProjectTitle      string                 `json:"project_title"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Labels            []taskExportJSONLabel  `json:"labels"`
	Buckets           []taskExportJSONBucket `json:"buckets"`
	BucketNames       []string               `json:"bucket_names"`
	DueDate           *time.Time             `json:"due_date"`
	PercentDone       float64                `json:"percent_done"`
	Done              bool                   `json:"done"`
	CreatedByID       int64                  `json:"created_by_id"`
	CreatedByUsername string                 `json:"created_by_username"`
	CreatedByName     string                 `json:"created_by_name"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type taskExportJSONLabel struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type taskExportJSONBucket struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	ProjectViewID int64  `json:"project_view_id"`
}

func decodeTaskExportJSON(t *testing.T, rec *httptest.ResponseRecorder) taskExportJSONDocument {
	t.Helper()
	var doc taskExportJSONDocument
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc), "body: %s", rec.Body.String())
	return doc
}

func taskExportCSVMap(t *testing.T, rec *httptest.ResponseRecorder) (map[string]int, [][]string) {
	t.Helper()
	require.True(t, bytes.HasPrefix(rec.Body.Bytes(), []byte{0xEF, 0xBB, 0xBF}), "CSV must start with a UTF-8 BOM")
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(rec.Body.Bytes(), []byte{0xEF, 0xBB, 0xBF})))
	rows, err := reader.ReadAll()
	require.NoError(t, err)
	require.NotEmpty(t, rows)
	headers := rows[0]
	index := make(map[string]int, len(headers))
	for i, header := range headers {
		index[header] = i
	}
	return index, rows[1:]
}

func csvRowByTaskID(t *testing.T, index map[string]int, rows [][]string, taskID string) []string {
	t.Helper()
	for _, row := range rows {
		if row[index["task_id"]] == taskID {
			return row
		}
	}
	require.FailNow(t, "task row not found", "task_id=%s", taskID)
	return nil
}

func TestHumaTaskExport(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	get := func(path string) *httptest.ResponseRecorder {
		return humaRequest(t, e, http.MethodGet, path, "", token, "")
	}

	t.Run("project CSV contains every required field and spreadsheet encoding", func(t *testing.T) {
		rec := get("/api/v2/projects/1/tasks/export?format=csv")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Type"), "text/csv")
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "attachment")
		assert.Contains(t, rec.Header().Get("Content-Disposition"), "project-1")
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

		index, rows := taskExportCSVMap(t, rec)
		for _, column := range []string{
			"task_id", "project_id", "project_name", "task_title", "description",
			"labels", "due_date_utc", "percent_done", "done", "created_by_username",
		} {
			assert.Contains(t, index, column)
		}
		require.GreaterOrEqual(t, len(rows), 19)

		for _, row := range rows {
			assert.Equal(t, "1", row[index["project_id"]])
		}

		first := csvRowByTaskID(t, index, rows, "1")
		assert.Equal(t, "Test1", first[index["project_name"]])
		assert.Equal(t, "task #1", first[index["task_title"]])
		assert.Equal(t, "Lorem Ipsum", first[index["description"]])
		assert.Contains(t, first[index["labels"]], "Label #4")
		assert.Contains(t, first[index["bucket_names"]], "testbucket1")
		assert.Equal(t, "user1", first[index["created_by_username"]])
		assert.Equal(t, "0", first[index["percent_done"]])
		assert.Equal(t, "false", first[index["done"]])
		assert.Empty(t, first[index["due_date_utc"]])

		progressTask := csvRowByTaskID(t, index, rows, "33")
		assert.Equal(t, "0.5", progressTask[index["percent_done"]])
	})

	t.Run("project JSON is one parseable document with nested labels and buckets", func(t *testing.T) {
		rec := get("/api/v2/projects/1/tasks/export?format=json&created_from=2018-12-01&created_to=2018-12-01")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")

		doc := decodeTaskExportJSON(t, rec)
		assert.Equal(t, 1, doc.SchemaVersion)
		require.Len(t, doc.Projects, 1)
		assert.EqualValues(t, 1, doc.Projects[0].ID)
		assert.Equal(t, "Test1", doc.Projects[0].Title)
		require.GreaterOrEqual(t, len(doc.Tasks), 19)

		byID := make(map[int64]taskExportJSONTask, len(doc.Tasks))
		for _, task := range doc.Tasks {
			byID[task.TaskID] = task
		}

		task1, ok := byID[1]
		require.True(t, ok)
		assert.Equal(t, "Test1", task1.ProjectTitle)
		assert.Equal(t, "user1", task1.CreatedByUsername)
		require.NotEmpty(t, task1.Labels)
		assert.Contains(t, task1.Labels[0].Title, "Label #4")
		require.NotEmpty(t, task1.Buckets)
		assert.Equal(t, "testbucket1", task1.Buckets[0].Title)
		assert.Contains(t, task1.BucketNames, "testbucket1")

		task33, ok := byID[33]
		require.True(t, ok)
		assert.InDelta(t, 0.5, task33.PercentDone, 1e-9)
	})

	t.Run("due date range filters rows inclusively", func(t *testing.T) {
		rec := get("/api/v2/projects/1/tasks/export?format=json&due_from=2018-11-30&due_to=2018-12-01")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		doc := decodeTaskExportJSON(t, rec)
		ids := make(map[int64]bool, len(doc.Tasks))
		for _, task := range doc.Tasks {
			ids[task.TaskID] = true
			require.NotNil(t, task.DueDate, "filtered due-date export must only contain dated tasks")
		}
		assert.True(t, ids[5])
		assert.True(t, ids[6])
		assert.False(t, ids[28], "task #28 is due on 2018-12-02 and must be excluded")
	})

	t.Run("global export accepts repeated project ids and enforces read permission", func(t *testing.T) {
		rec := get("/api/v2/tasks/export?format=json&project_ids=1")
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
		doc := decodeTaskExportJSON(t, rec)
		require.NotEmpty(t, doc.Tasks)
		for _, task := range doc.Tasks {
			assert.EqualValues(t, 1, task.ProjectID)
		}

		// Project 2 is not readable by user1; project-scoped access is checked
		// before any archive bytes are returned.
		rec = get("/api/v2/tasks/export?format=json&project_ids=1&project_ids=2")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())

		rec = get("/api/v2/projects/2/tasks/export?format=csv")
		assert.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("invalid time ranges are rejected before streaming", func(t *testing.T) {
		rec := get("/api/v2/projects/1/tasks/export?format=json&created_from=2026-01-02&created_to=2026-01-01")
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("unauthenticated requests are rejected", func(t *testing.T) {
		rec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/export?format=csv", "", "", "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "body: %s", rec.Body.String())
	})
}
