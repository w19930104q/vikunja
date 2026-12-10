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

type projectTemplateListBody struct {
	Body Paginated[*models.ProjectTemplate]
}

type projectTemplateReadBody struct {
	models.ProjectTemplate
	MaxPermission models.Permission `json:"max_permission" readOnly:"true" doc:"The maximum permission the requesting user has on this template (0=read, 1=read/write, 2=admin). All authenticated users can read and instantiate templates; only the owner and instance admins can edit or delete them."`
}

// RegisterProjectTemplateRoutes wires project template CRUD and instantiation onto Huma.
func RegisterProjectTemplateRoutes(api huma.API) {
	tags := []string{"project-templates"}

	Register(api, huma.Operation{
		OperationID: "project-templates-list",
		Summary:     "List project templates",
		Description: "Returns all project templates available to the authenticated user. Templates are reusable across users in the instance; only their owners and instance administrators can modify or delete them.",
		Method:      http.MethodGet,
		Path:        "/project-templates",
		Tags:        tags,
	}, projectTemplatesList)

	Register(api, huma.Operation{
		OperationID: "project-templates-read",
		Summary:     "Get a project template",
		Description: "Returns a project template and its portable snapshot. Sends an ETag; pass it as If-None-Match on a later read to get a 304 Not Modified.",
		Method:      http.MethodGet,
		Path:        "/project-templates/{id}",
		Tags:        tags,
	}, projectTemplatesRead)

	Register(api, huma.Operation{
		OperationID: "project-templates-create",
		Summary:     "Create a project template",
		Description: "Creates a template from an explicit snapshot. To capture the lists, labels, views and field structure of an existing project, use POST /projects/{project}/project-templates instead.",
		Method:      http.MethodPost,
		Path:        "/project-templates",
		Tags:        tags,
	}, projectTemplatesCreate)

	Register(api, huma.Operation{
		OperationID: "project-templates-update",
		Summary:     "Update a project template",
		Description: "Replaces the template's mutable fields. Only the template owner or an instance administrator may update it. Use PATCH for a partial update.",
		Method:      http.MethodPut,
		Path:        "/project-templates/{id}",
		Tags:        tags,
	}, projectTemplatesUpdate)

	Register(api, huma.Operation{
		OperationID: "project-templates-delete",
		Summary:     "Delete a project template",
		Description: "Deletes the template only. Projects already created from it own their copied views, columns and labels and remain unchanged.",
		Method:      http.MethodDelete,
		Path:        "/project-templates/{id}",
		Tags:        tags,
	}, projectTemplatesDelete)

	Register(api, huma.Operation{
		OperationID: "projects-create-template",
		Summary:     "Save a project as a template",
		Description: "Captures the source project's properties, views, lists, kanban columns, filter configuration and labels into a new project template. The caller needs read access to the source project. The snapshot contains no source ids, so later changes to the source project do not update the template.",
		Method:      http.MethodPost,
		Path:        "/projects/{project}/project-templates",
		Tags:        tags,
	}, projectTemplatesCreateFromProject)

	Register(api, huma.Operation{
		OperationID: "project-templates-instantiate",
		Summary:     "Create a project from a template",
		Description: "Creates a complete independent project by copying the template snapshot in one transaction. Every view, column and label receives new ids. If parent_project_id is supplied, the caller needs write access to that parent. Concurrent calls with the same template create separate projects.",
		Method:      http.MethodPost,
		Path:        "/project-templates/{id}/instantiate",
		Tags:        tags,
	}, projectTemplatesInstantiate)
}

func init() { AddRouteRegistrar(RegisterProjectTemplateRoutes) }

func projectTemplatesList(ctx context.Context, in *struct {
	ListParams
}) (*projectTemplateListBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	result, _, total, err := handler.DoReadAll(ctx, &models.ProjectTemplate{}, a, in.Q, in.Page, in.PerPage)
	if err != nil {
		return nil, translateDomainError(err)
	}
	items, ok := result.([]*models.ProjectTemplate)
	if !ok {
		return nil, fmt.Errorf("ProjectTemplate.ReadAll returned unexpected type %T", result)
	}
	return &projectTemplateListBody{Body: NewPaginated(items, total, in.Page, in.PerPage)}, nil
}

func projectTemplatesRead(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the project template."`
	conditional.Params
}) (*singleReadBody[projectTemplateReadBody], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	template := &models.ProjectTemplate{ID: in.ID}
	maxPermission, err := handler.DoReadOne(ctx, template, a)
	if err != nil {
		return nil, translateDomainError(err)
	}
	body := &projectTemplateReadBody{
		ProjectTemplate: *template,
		MaxPermission:   models.Permission(maxPermission),
	}
	return conditionalReadResponse(&in.Params, body, template.Updated, maxPermission)
}

func projectTemplatesCreate(ctx context.Context, in *struct {
	Body models.ProjectTemplate
}) (*singleBody[models.ProjectTemplate], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.DoCreate(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.ProjectTemplate]{Body: &in.Body}, nil
}

func projectTemplatesUpdate(ctx context.Context, in *struct {
	ID   int64 `path:"id" doc:"The numeric id of the project template."`
	Body projectTemplateReadBody
}) (*singleBody[models.ProjectTemplate], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	template := &in.Body.ProjectTemplate
	template.ID = in.ID
	if err := handler.DoUpdate(ctx, template, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.ProjectTemplate]{Body: template}, nil
}

func projectTemplatesDelete(ctx context.Context, in *struct {
	ID int64 `path:"id" doc:"The numeric id of the project template."`
}) (*emptyBody, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.DoDelete(ctx, &models.ProjectTemplate{ID: in.ID}, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &emptyBody{}, nil
}

func projectTemplatesCreateFromProject(ctx context.Context, in *struct {
	ProjectID int64 `path:"project" doc:"The numeric id of the source project."`
	Body      models.ProjectTemplateFromProject
}) (*singleBody[models.ProjectTemplateFromProject], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	in.Body.ProjectID = in.ProjectID
	if err := handler.DoCreate(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.ProjectTemplateFromProject]{Body: &in.Body}, nil
}

func projectTemplatesInstantiate(ctx context.Context, in *struct {
	ID   int64 `path:"id" doc:"The numeric id of the project template."`
	Body models.ProjectTemplateInstantiation
}) (*singleBody[models.ProjectTemplateInstantiation], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	in.Body.TemplateID = in.ID
	if err := doTemplateCreateWithLockRetry(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.ProjectTemplateInstantiation]{Body: &in.Body}, nil
}
