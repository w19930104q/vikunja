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
	"net/http"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"

	"github.com/danielgtaylor/huma/v2"
)

// RegisterBucketWIPExemptionRoutes wires the admin-only per-task WIP override.
func RegisterBucketWIPExemptionRoutes(api huma.API) {
	tags := []string{"projects"}

	Register(api, huma.Operation{
		OperationID: "bucket-wip-exemption-update",
		Summary:     "Grant or revoke a column WIP exemption",
		Description: "Temporarily exempts one task currently placed in a kanban bucket from that column's wip_limit, or removes the exemption. Only project admins (including the instance admin bypass) may change an exemption. The exemption is scoped to the task's placement in this view and is cleared when the task moves to another column. The response contains the bucket's authoritative WIP count and exempt task IDs.",
		Method:      http.MethodPut,
		Path:        "/projects/{project}/views/{view}/buckets/{bucket}/tasks/{task}/wip-exemption",
		Tags:        tags,
	}, bucketWIPExemptionUpdate)
}

func init() { AddRouteRegistrar(RegisterBucketWIPExemptionRoutes) }

func bucketWIPExemptionUpdate(ctx context.Context, in *struct {
	ProjectID int64 `path:"project"`
	ViewID    int64 `path:"view"`
	BucketID  int64 `path:"bucket"`
	TaskID    int64 `path:"task"`
	Body      struct {
		Exempt bool `json:"exempt" doc:"Set true to exempt the task from the column WIP limit; false revokes the current exemption."`
	}
}) (*singleBody[models.Bucket], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}

	s := db.NewSession()
	defer s.Close()

	bucket, err := models.SetBucketWIPExemption(
		s,
		a,
		in.ProjectID,
		in.ViewID,
		in.BucketID,
		in.TaskID,
		in.Body.Exempt,
	)
	if err != nil {
		_ = s.Rollback()
		events.CleanupPending(s)
		return nil, translateDomainError(err)
	}

	if err = s.Commit(); err != nil {
		events.CleanupPending(s)
		return nil, translateDomainError(err)
	}

	events.DispatchPending(ctx, s)
	return &singleBody[models.Bucket]{Body: bucket}, nil
}
