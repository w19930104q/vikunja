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

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/conditional"
)

type taskTemplateListBody struct {
	Body Paginated[*models.TaskTemplate]
}

type taskTemplateReadBody struct {
	models.TaskTemplate
	MaxPermission models.Permission `json:"max_permission" readOnly:"true" doc:"The maximum permission the requesting user has on this template (0=read, 1=read/write, 2=admin). All authenticated users can read and use templates; only the owner and instance admins can edit or delete them."`
}

// RegisterTaskTemplateRoutes wires task template CRUD and task instantiation onto Huma.
func RegisterTaskTemplateRoutes(api huma.API) {
	tags := []string{"task-templates"}

	Register(api, huma.Operation{
		OperationID: "task-templates-list",
		Summary:     "List task templates",
		Description: "Returns all task templates available to the authenticated user.",
		Method:      http.MethodGet,
		Path:        "/task-templates",
		Tags:        tags,
	}, taskTemplatesList)

	Register(api, huma.Operation{
		OperationID: "task-templates-read",
		Summary:     "Get a task template",
		Description: "Returns a task template with its prefilled title, description and labels. Sends an ETag; pass it as If-None-Match on a later read to get a 304 Not Modified.",
		Method:      http.MethodGet,
		Path:        "/task-templates/{id}",
		Tags:        tags,
	}, taskTemplatesRead)

	Register(api, huma.Operation{
		OperationID: "task-templates-create",
		Summary:     "Create a task template",
		Description: "Creates a reusable task preset containing a title, description and label names/colors.",
		Method:      http.MethodPost,
		Path:        "/task-templates",
		Tags:        tags,
	}, taskTemplatesCreate)

	Register(api, huma.Operation{
		OperationID: "task-templates-update",
		Summary:     "Update a task template",
		Description: "Replaces the template's title, description and labels. Only the owner or an instance administrator may update it. Use PATCH for a partial update.",
		Method:      http.MethodPut,
		Path:        "/task-templates/{id}",
		Tags:        tags,
	}, taskTemplatesUpdate)

	Register(api, huma.Operation{
		OperationID: "task-templates-delete",
		Summary:     "Delete a task template",
		Description: "Deletes the template only. Tasks already created from it retain their title, description and labels.",
		Method:      http.MethodDelete,
		Path:        "/task-templates/{id}",
		Tags:        tags,
	}, taskTemplatesDelete)

	Register(api, huma.Operation{
		OperationID: "task-templates-create-task",
		Summary:     "Create a task from a task template",
		Description: "Creates a task in the supplied project with the template's title and description, then attaches the template labels. The caller needs write access to the target project. Existing visible labels with the same title are reused; missing labels are created with the template colors.",
		Method:      http.MethodPost,
		Path:        "/task-templates/{id}/tasks",
		Tags:        tags,
	}, taskTemplatesCreateTask)
}

func init() { AddRouteRegistrar(RegisterTaskTemplateRoutes) }

func taskTemplatesList(ctx context.Context, in *struct {
	ListParams
}) (*taskTemplateListBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	result, _, total, err := handler.DoReadAll(ctx, &models.TaskTemplate{}, a, in.Q, in.Page, in.PerPage)
	if err != nil {
		return nil, translateDomainError(err)
	}
	items, ok := result.([]*models.TaskTemplate)
	if !ok {
		return nil, fmt.Errorf("TaskTemplate.ReadAll returned unexpected type %T", result)
	}
	return &taskTemplateListBody{Body: NewPaginated(items, total, in.Page, in.PerPage)}, nil
}

func taskTemplatesRead(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the task template."`
	conditional.Params
}) (*singleReadBody[taskTemplateReadBody], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	template := &models.TaskTemplate{ID: in.ID}
	maxPermission, err := handler.DoReadOne(ctx, template, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	body := &taskTemplateReadBody{
		TaskTemplate:  *template,
		MaxPermission: models.Permission(maxPermission),
	}
	return conditionalReadResponse(&in.Params, body, template.Updated, maxPermission)
}

func taskTemplatesCreate(ctx context.Context, in *struct {
	Body models.TaskTemplate
}) (*singleBody[models.TaskTemplate], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.DoCreate(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.TaskTemplate]{Body: &in.Body}, nil
}

func taskTemplatesUpdate(ctx context.Context, in *struct {
	ID   int64 `path:"id" doc:"The numeric id of the task template."`
	Body taskTemplateReadBody
}) (*singleBody[models.TaskTemplate], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	template := &in.Body.TaskTemplate
	template.ID = in.ID
	if err := handler.DoUpdate(ctx, template, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.TaskTemplate]{Body: template}, nil
}

func taskTemplatesDelete(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the task template."`
}) (*emptyBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.DoDelete(ctx, &models.TaskTemplate{ID: in.ID}, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &emptyBody{}, nil
}

func taskTemplatesCreateTask(ctx context.Context, in *struct {
	ID   int64 `path:"id" doc:"The numeric id of the task template."`
	Body models.TaskTemplateInstantiation
}) (*singleBody[models.TaskTemplateInstantiation], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	in.Body.TemplateID = in.ID
	if err := doTemplateCreateWithLockRetry(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.TaskTemplateInstantiation]{Body: &in.Body}, nil
}
