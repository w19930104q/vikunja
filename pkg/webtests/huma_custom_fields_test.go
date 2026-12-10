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
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type customFieldWire struct {
	ID      int64 `json:"id"`
	Options []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	} `json:"options"`
}

type customFieldUsageWire struct {
	TaskCount int64 `json:"task_count"`
}

func TestHumaCustomFields(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	token := humaTokenFor(t, &testuser1)

	createBody := `{
		"title": "Huma Customer Field",
		"type": "select",
		"options": [
			{"title": "Acme"},
			{"title": "Beta"}
		]
	}`
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/custom-fields", createBody, token, "")
	require.Equal(t, http.StatusCreated, rec.Code, "create field: %s", rec.Body.String())

	var field customFieldWire
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &field))
	require.NotZero(t, field.ID)
	require.Len(t, field.Options, 2)
	firstOption := field.Options[0]
	secondOption := field.Options[1]

	listRec := humaRequest(t, e, http.MethodGet, "/api/v2/projects/1/custom-fields?per_page=50", "", token, "")
	require.Equal(t, http.StatusOK, listRec.Code, listRec.Body.String())
	assert.Contains(t, listRec.Body.String(), "Huma Customer Field")

	valueBody := fmt.Sprintf(`{"values":[{"field_id":%d,"option_id":%d}]}`, field.ID, firstOption.ID)
	valueRec := humaRequest(t, e, http.MethodPut, "/api/v2/tasks/1/custom-field-values", valueBody, token, "")
	require.Equal(t, http.StatusOK, valueRec.Code, "set value: %s", valueRec.Body.String())
	assert.Contains(t, valueRec.Body.String(), "Acme")

	taskRec := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/1", "", token, "")
	require.Equal(t, http.StatusOK, taskRec.Code, taskRec.Body.String())
	assert.Contains(t, taskRec.Body.String(), `"custom_fields"`)
	assert.Contains(t, taskRec.Body.String(), "Acme")

	filterQuery := url.Values{}
	filterQuery.Set("filter", fmt.Sprintf("custom_field_%d = %d", field.ID, firstOption.ID))
	filterQuery.Set("per_page", "100")
	filterRec := humaRequest(t, e, http.MethodGet, "/api/v2/projects/1/tasks?"+filterQuery.Encode(), "", token, "")
	require.Equal(t, http.StatusOK, filterRec.Code, filterRec.Body.String())
	assert.Contains(t, filterRec.Body.String(), `"id":1`)

	usageRec := humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/custom-fields/%d/usage", field.ID), "", token, "")
	require.Equal(t, http.StatusOK, usageRec.Code, usageRec.Body.String())
	var usage customFieldUsageWire
	require.NoError(t, json.Unmarshal(usageRec.Body.Bytes(), &usage))
	assert.GreaterOrEqual(t, usage.TaskCount, int64(1))

	csvRec := humaRequest(t, e, http.MethodGet, "/api/v2/projects/1/custom-fields/export", "", token, "")
	require.Equal(t, http.StatusOK, csvRec.Code, csvRec.Body.String())
	assert.Contains(t, csvRec.Result().Header.Get("Content-Type"), "text/csv")
	csvText := csvRec.Body.String()
	assert.True(t, strings.HasPrefix(csvText, "\xEF\xBB\xBF"), "CSV should start with a UTF-8 BOM")
	assert.Contains(t, csvText, "Huma Customer Field")
	assert.Contains(t, csvText, "Acme")

	renameBody := fmt.Sprintf(`{
		"title": "Huma Customer Field",
		"type": "select",
		"options": [
			{"id":%d,"title":"Acme Renamed"},
			{"id":%d,"title":"Beta"}
		]
	}`, firstOption.ID, secondOption.ID)
	updateRec := humaRequest(t, e, http.MethodPut, fmt.Sprintf("/api/v2/custom-fields/%d", field.ID), renameBody, token, "")
	require.Equal(t, http.StatusOK, updateRec.Code, "rename option: %s", updateRec.Body.String())
	assert.Contains(t, updateRec.Body.String(), "Acme Renamed")

	taskAfterRename := humaRequest(t, e, http.MethodGet, "/api/v2/tasks/1", "", token, "")
	require.Equal(t, http.StatusOK, taskAfterRename.Code, taskAfterRename.Body.String())
	assert.Contains(t, taskAfterRename.Body.String(), "Acme Renamed")
	assert.NotContains(t, taskAfterRename.Body.String(), `"display_value":"Acme"`)

	deleteRec := humaRequest(t, e, http.MethodDelete, fmt.Sprintf("/api/v2/custom-fields/%d", field.ID), "", token, "")
	require.Equal(t, http.StatusNoContent, deleteRec.Code, deleteRec.Body.String())

	unauthorized := humaRequest(t, e, http.MethodGet, "/api/v2/projects/1/custom-fields", "", "", "")
	assert.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	otherUserToken := humaTokenFor(t, &testuser2)
	forbiddenList := humaRequest(t, e, http.MethodGet, "/api/v2/projects/1/custom-fields", "", otherUserToken, "")
	assert.Equal(t, http.StatusForbidden, forbiddenList.Code, forbiddenList.Body.String())

	forbiddenCreate := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/custom-fields", createBody, otherUserToken, "")
	assert.Equal(t, http.StatusForbidden, forbiddenCreate.Code, forbiddenCreate.Body.String())
}
