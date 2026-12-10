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

package apiv2

import (
	"context"
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/conditional"
)

type customFieldListBody struct {
	Body Paginated[*models.CustomField]
}

type customFieldReadBody struct {
	models.CustomField
	MaxPermission models.Permission `json:"max_permission" readOnly:"true" doc:"The maximum permission the requesting user has on the field's project (0=read, 1=read/write, 2=admin)."`
}

type customFieldUsageBody struct {
	Body *models.CustomFieldUsage
}

type taskCustomFieldValuesBody struct {
	Body *models.TaskCustomFieldValueSet
}

type customFieldCSVResponse struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

// RegisterCustomFieldRoutes wires project custom field definitions, task values and CSV export.
func RegisterCustomFieldRoutes(api huma.API) {
	tags := []string{"custom-fields"}

	Register(api, huma.Operation{
		OperationID:   "project-custom-fields-list",
		Summary:       "List a project's custom fields",
		Description:   "Returns the custom field definitions and dropdown options for the project. Requires read access to the project.",
		Method:        http.MethodGet,
		Path:          "/projects/{project}/custom-fields",
		Tags:          tags,
		DefaultStatus: http.StatusOK,
	}, customFieldsList)

	Register(api, huma.Operation{
		OperationID: "project-custom-fields-create",
		Summary:     "Create a project custom field",
		Description: "Creates a text, number, select or date field in the project. Requires project admin permission. Select options are created with the field.",
		Method:      http.MethodPost,
		Path:        "/projects/{project}/custom-fields",
		Tags:        tags,
	}, customFieldCreate)

	Register(api, huma.Operation{
		OperationID: "custom-fields-read",
		Summary:     "Get a custom field",
		Description: "Returns one field with its options. Sends an ETag; pass it as If-None-Match for a conditional read.",
		Method:      http.MethodGet,
		Path:        "/custom-fields/{id}",
		Tags:        tags,
	}, customFieldRead)

	Register(api, huma.Operation{
		OperationID: "custom-fields-update",
		Summary:     "Update a custom field",
		Description: "Updates the field title, position and option set. Requires project admin. Renaming an option keeps its stable id and updates existing task values to the new label; removing an option preserves existing values as legacy text. The field type cannot change.",
		Method:      http.MethodPut,
		Path:        "/custom-fields/{id}",
		Tags:        tags,
	}, customFieldUpdate)

	Register(api, huma.Operation{
		OperationID: "custom-fields-delete",
		Summary:     "Delete a custom field",
		Description: "Deletes the field, its options and every task value. Requires project admin. Call the usage endpoint first to show the number of affected tasks in the confirmation prompt.",
		Method:      http.MethodDelete,
		Path:        "/custom-fields/{id}",
		Tags:        tags,
	}, customFieldDelete)

	Register(api, huma.Operation{
		OperationID: "custom-fields-usage",
		Summary:     "Get custom field deletion impact",
		Description: "Returns the number of non-trashed tasks with values and the total stored value rows. Requires project admin.",
		Method:      http.MethodGet,
		Path:        "/custom-fields/{id}/usage",
		Tags:        tags,
	}, customFieldUsage)

	Register(api, huma.Operation{
		OperationID: "tasks-custom-field-values-update",
		Summary:     "Set a task's custom field values",
		Description: "Upserts or clears the supplied field values for one task. Requires write access to the task's project. Values are validated against the project's current field types and select options.",
		Method:      http.MethodPut,
		Path:        "/tasks/{task}/custom-field-values",
		Tags:        []string{"tasks"},
	}, taskCustomFieldValuesUpdate)

	Register(api, huma.Operation{
		OperationID: "project-custom-fields-export-csv",
		Summary:     "Export project tasks and custom fields as CSV",
		Description: "Returns a CSV with core task columns and one column per custom field. The same filter, search and sort query parameters as the task list are supported; pagination is ignored so the complete filtered result is exported.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/custom-fields/export",
		Tags:        tags,
		Responses: map[string]*huma.Response{
			"200": {
				Description: "CSV file with UTF-8 BOM and custom field columns.",
				Content: map[string]*huma.MediaType{
					"text/csv": {
						Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"},
					},
				},
			},
		},
	}, projectCustomFieldsCSV)
}

func init() { AddRouteRegistrar(RegisterCustomFieldRoutes) }

func customFieldsList(ctx context.Context, in *struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	ListParams
}) (*customFieldListBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	result, _, total, err := handler.DoReadAll(ctx, &models.CustomField{ProjectID: in.ProjectID}, a, in.Q, in.Page, in.PerPage)
	if err != nil {
		return nil, translateDomainError(err)
	}
	items, ok := result.([]*models.CustomField)
	if !ok {
		return nil, fmt.Errorf("CustomField.ReadAll returned unexpected type %T", result)
	}
	return &customFieldListBody{Body: NewPaginated(items, total, in.Page, in.PerPage)}, nil
}

func customFieldCreate(ctx context.Context, in *struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	Body      models.CustomField
}) (*singleBody[models.CustomField], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	in.Body.ProjectID = in.ProjectID
	in.Body.ID = 0
	if err := handler.DoCreate(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.CustomField]{Body: &in.Body}, nil
}

func customFieldRead(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the custom field."`
	conditional.Params
}) (*singleReadBody[customFieldReadBody], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	field := &models.CustomField{ID: in.ID}
	maxPermission, err := handler.DoReadOne(ctx, field, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	body := &customFieldReadBody{
		CustomField:   *field,
		MaxPermission: models.Permission(maxPermission),
	}
	return conditionalReadResponse(&in.Params, body, field.Updated, maxPermission)
}

func customFieldUpdate(ctx context.Context, in *struct {
	ID   int64 `path:"id" doc:"The numeric id of the custom field."`
	Body customFieldReadBody
}) (*singleBody[models.CustomField], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	field := &in.Body.CustomField
	field.ID = in.ID
	if err := handler.DoUpdate(ctx, field, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.CustomField]{Body: field}, nil
}

func customFieldDelete(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the custom field."`
}) (*emptyBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.DoDelete(ctx, &models.CustomField{ID: in.ID}, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &emptyBody{}, nil
}

func customFieldUsage(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the custom field."`
}) (*customFieldUsageBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewReadSession()
	defer s.Close()

	field := &models.CustomField{ID: in.ID}
	canDelete, err := field.CanDelete(s, a)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if !canDelete {
		_ = s.Rollback()
		return nil, huma.Error403Forbidden("forbidden")
	}
	usage, err := models.CountCustomFieldUsage(s, in.ID)
	if err != nil {
		_ = s.Rollback()
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		return nil, translateDomainError(err)
	}
	return &customFieldUsageBody{Body: usage}, nil
}

func taskCustomFieldValuesUpdate(ctx context.Context, in *struct {
	TaskID int64 `path:"task" doc:"The numeric id of the task."`
	Body   models.SetTaskCustomFieldValuesRequest
}) (*taskCustomFieldValuesBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	s := db.NewSession()
	defer s.Close()

	task := &models.Task{ID: in.TaskID}
	canUpdate, err := task.CanUpdate(s, a)
	if err != nil {
		_ = s.Rollback()
		events.CleanupPending(s)
		return nil, translateDomainError(err)
	}
	if !canUpdate {
		_ = s.Rollback()
		events.CleanupPending(s)
		return nil, huma.Error403Forbidden("forbidden")
	}

	result, err := models.SetTaskCustomFieldValues(s, a, in.TaskID, in.Body.Values)
	if err != nil {
		_ = s.Rollback()
		events.CleanupPending(s)
		return nil, translateDomainError(err)
	}
	if err := s.Commit(); err != nil {
		events.CleanupPending(s)
		return nil, translateDomainError(err)
	}
	events.DispatchPending(ctx, s)
	return &taskCustomFieldValuesBody{Body: result}, nil
}

func projectCustomFieldsCSV(ctx context.Context, in *struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the project."`
	TaskListQueryParams
}) (*customFieldCSVResponse, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	accessSession := db.NewReadSession()
	project := &models.Project{ID: in.ProjectID}
	canRead, _, err := project.CanRead(accessSession, a)
	if err != nil {
		_ = accessSession.Rollback()
		_ = accessSession.Close()
		return nil, translateDomainError(err)
	}
	if !canRead {
		_ = accessSession.Rollback()
		_ = accessSession.Close()
		return nil, huma.Error403Forbidden("forbidden")
	}
	fields, err := models.GetCustomFieldsForProject(accessSession, in.ProjectID)
	_ = accessSession.Close()
	if err != nil {
		return nil, translateDomainError(err)
	}

	collection, err := in.filters().collection(in.ProjectID, 0, true)
	if err != nil {
		return nil, err
	}
	result, _, _, err := handler.DoReadAll(ctx, collection, a, in.Q, 0, -1)
	if err != nil {
		return nil, translateDomainError(err)
	}
	tasks, ok := result.([]*models.Task)
	if !ok {
		return nil, fmt.Errorf("TaskCollection.ReadAll returned unexpected type %T", result)
	}
	csvBytes, err := models.BuildProjectCustomFieldsCSV(fields, tasks)
	if err != nil {
		return nil, translateDomainError(err)
	}
	return &customFieldCSVResponse{
		ContentType:        "text/csv; charset=utf-8",
		ContentDisposition: fmt.Sprintf(`attachment; filename="project-%d-custom-fields.csv"`, in.ProjectID),
		Body:               csvBytes,
	}, nil
}
