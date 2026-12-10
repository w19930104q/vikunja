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
	"strings"
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHumaBucketWIPLimits(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	createRec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/views/4/buckets",
		`{"title":"WIP API","wip_limit":1}`, token, "")
	require.Equal(t, http.StatusCreated, createRec.Code, "body: %s", createRec.Body.String())

	var bucket models.Bucket
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &bucket))
	require.NotZero(t, bucket.ID)
	assert.Equal(t, int64(1), bucket.WIPLimit)

	movePath := fmt.Sprintf("/api/v2/projects/1/views/4/buckets/%d/tasks", bucket.ID)
	exemptionPath := func(taskID int64) string {
		return fmt.Sprintf("/api/v2/projects/1/views/4/buckets/%d/tasks/%d/wip-exemption", bucket.ID, taskID)
	}

	rec := humaRequest(t, e, http.MethodPut, movePath, `{"task_id":3}`, token, "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	rec = humaRequest(t, e, http.MethodPut, movePath, `{"task_id":4}`, token, "")
	require.Equal(t, http.StatusPreconditionFailed, rec.Code, "body: %s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`"code":%d`, models.ErrCodeBucketWIPLimitExceeded))

	rec = humaRequest(t, e, http.MethodPut, exemptionPath(3), `{"exempt":true}`, token, "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var exempted models.Bucket
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exempted))
	assert.Equal(t, int64(0), exempted.WIPCount)
	assert.Equal(t, []int64{3}, exempted.WIPExemptTaskIDs)

	rec = humaRequest(t, e, http.MethodPut, movePath, `{"task_id":4}`, token, "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	rec = humaRequest(t, e, http.MethodPut, movePath, `{"task_id":5}`, token, "")
	require.Equal(t, http.StatusPreconditionFailed, rec.Code, "body: %s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`"code":%d`, models.ErrCodeBucketWIPLimitExceeded))

	rec = humaRequest(t, e, http.MethodPut, exemptionPath(3), `{"exempt":false}`, token, "")
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())
	var revoked models.Bucket
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &revoked))
	assert.Equal(t, int64(2), revoked.WIPCount)
	assert.Empty(t, revoked.WIPExemptTaskIDs)

	rec = humaRequest(t, e, http.MethodPut, exemptionPath(1), `{"exempt":true}`, token, "")
	require.Equal(t, http.StatusConflict, rec.Code, "body: %s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), fmt.Sprintf(`"code":%d`, models.ErrCodeWIPExemptionTaskNotInBucket))

	foreignToken := humaTokenFor(t, &testuser15)
	rec = humaRequest(t, e, http.MethodPut, exemptionPath(3), `{"exempt":true}`, foreignToken, "")
	require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())

	// User 1 has write access to project 10 but not project-admin permission.
	rec = humaRequest(t, e, http.MethodPut,
		"/api/v2/projects/10/views/40/buckets/10/tasks/19/wip-exemption",
		`{"exempt":true}`, token, "")
	require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())
}

func TestHumaBucketWIPConcurrentMove(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	shareSession := db.NewSession()
	defer shareSession.Close()
	_, err = shareSession.Insert(&models.ProjectUser{
		UserID:     testuser2.ID,
		ProjectID:  1,
		Permission: models.PermissionWrite,
	})
	require.NoError(t, err)
	require.NoError(t, shareSession.Commit())
	secondToken := humaTokenFor(t, &testuser2)

	createRec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/views/4/buckets",
		`{"title":"Concurrent WIP API","wip_limit":1}`, token, "")
	require.Equal(t, http.StatusCreated, createRec.Code, "body: %s", createRec.Body.String())

	var bucket models.Bucket
	require.NoError(t, json.Unmarshal(createRec.Body.Bytes(), &bucket))
	movePath := fmt.Sprintf("/api/v2/projects/1/views/4/buckets/%d/tasks", bucket.ID)

	type concurrentResult struct {
		code int
		body string
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan concurrentResult, 2)

	participants := []struct {
		taskID int64
		token  string
	}{
		{taskID: 1, token: token},
		{taskID: 9, token: secondToken},
	}
	for _, participant := range participants {
		wg.Add(1)
		go func(participant struct {
			taskID int64
			token  string
		}) {
			defer wg.Done()
			<-start
			req := httptest.NewRequest(http.MethodPut, movePath,
				strings.NewReader(fmt.Sprintf(`{"task_id":%d}`, participant.taskID)))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+participant.token)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			results <- concurrentResult{code: rec.Code, body: rec.Body.String()}
		}(participant)
	}

	close(start)
	wg.Wait()
	close(results)

	var succeeded, rejected int
	for result := range results {
		switch result.code {
		case http.StatusOK:
			succeeded++
		case http.StatusPreconditionFailed:
			rejected++
			assert.Contains(t, result.body, fmt.Sprintf(`"code":%d`, models.ErrCodeBucketWIPLimitExceeded))
		default:
			t.Fatalf("unexpected concurrent response %d: %s", result.code, result.body)
		}
	}
	assert.Equal(t, 1, succeeded)
	assert.Equal(t, 1, rejected)

	s := db.NewSession()
	defer s.Close()
	count, err := s.Where("bucket_id = ?", bucket.ID).Count(&models.TaskBucket{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}
