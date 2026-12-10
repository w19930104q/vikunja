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
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/modules/humabridge"
	"code.vikunja.io/api/pkg/richtext"
	"code.vikunja.io/api/pkg/web"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humaecho"
)

// taskExportQuery holds the archive options shared by the global and
// project-scoped export routes. The query fields stay direct on this exported
// embedded type, matching TaskListQueryParams's Huma binding requirement.
type TaskExportQuery struct {
	Format            string  `query:"format" enum:"csv,json" doc:"Output format. Defaults to CSV; JSON is a single parseable document containing projects and tasks."`
	DescriptionFormat string  `query:"description_format" enum:"html,markdown" doc:"How task and project descriptions are serialized. Stored descriptions are HTML; use markdown for a readable plain-text archive."`
	ProjectIDs        []int64 `query:"project_ids,explode" doc:"Project ids to export. Repeat the parameter or pass a comma-separated list. When omitted, every project the authenticated principal can read is exported."`
	CreatedFrom       string  `query:"created_from" doc:"Inclusive task creation lower bound. Accepts RFC 3339, YYYY-MM-DD or common date-time layouts in UTC."`
	CreatedTo         string  `query:"created_to" doc:"Inclusive task creation upper bound. A date-only value covers the whole UTC day."`
	DueFrom           string  `query:"due_from" doc:"Inclusive due-date lower bound in UTC. Tasks without a due date are excluded when either due range bound is set."`
	DueTo             string  `query:"due_to" doc:"Inclusive due-date upper bound in UTC. A date-only value covers the whole UTC day."`
	From              string  `query:"from" hidden:"true" doc:"Alias for created_from."`
	To                string  `query:"to" hidden:"true" doc:"Alias for created_to."`
	Accept            string  `header:"Accept" hidden:"true" doc:"Used to choose JSON when format is omitted and the client accepts application/json."`
}

type taskExportAllInput struct {
	TaskExportQuery
}

type taskExportProjectInput struct {
	Project int64 `path:"project" doc:"The numeric id of the project/list to export."`
	TaskExportQuery
}

// RegisterTaskExportRoutes wires the streaming audit exports.
func RegisterTaskExportRoutes(api huma.API) {
	tags := []string{"tasks"}
	binaryResponses := map[string]*huma.Response{
		"200": {
			Description: "A streaming task archive. CSV includes a UTF-8 BOM and quoted RFC 4180 rows; JSON is one object with projects and tasks arrays.",
			Content: map[string]*huma.MediaType{
				"text/csv": {
					Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"},
				},
				"application/json": {
					Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"},
				},
			},
		},
	}

	Register(api, huma.Operation{
		OperationID: "tasks-export",
		Summary:     "Export tasks as CSV or JSON",
		Description: "Streams a consistent snapshot of tasks the caller can read, including title, description, labels, due date, progress, project/list and creator. Filter by repeated project_ids and creation or due-date ranges. The export uses one repeatable-read database snapshot and primary-key batches, so tasks created during the request are either all visible or all excluded from the snapshot boundary. CSV is UTF-8 with BOM and CRLF quoting for spreadsheet software; JSON is a single program-readable document. Responses are not cached.",
		Method:      http.MethodGet,
		Path:        "/tasks/export",
		Tags:        tags,
		Responses:   binaryResponses,
	}, tasksExportAll)

	Register(api, huma.Operation{
		OperationID: "project-tasks-export",
		Summary:     "Export one project's tasks as CSV or JSON",
		Description: "Streams the same consistent task archive as GET /tasks/export, restricted to the project in the path. Requires read access to that project. Time-range and output options are identical to the global export.",
		Method:      http.MethodGet,
		Path:        "/projects/{project}/tasks/export",
		Tags:        tags,
		Responses:   binaryResponses,
	}, projectTasksExport)
}

func init() { AddRouteRegistrar(RegisterTaskExportRoutes) }

func tasksExportAll(ctx context.Context, in *taskExportAllInput) (*huma.StreamResponse, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	return streamTaskExport(ctx, a, in.TaskExportQuery, 0)
}

func projectTasksExport(ctx context.Context, in *taskExportProjectInput) (*huma.StreamResponse, error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	return streamTaskExport(ctx, a, in.TaskExportQuery, in.Project)
}

func streamTaskExport(ctx context.Context, auth web.Auth, q TaskExportQuery, pathProjectID int64) (*huma.StreamResponse, error) {
	format, err := resolveTaskExportFormat(q.Format, q.Accept)
	if err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}

	filter, err := buildTaskExportFilter(ctx, q, pathProjectID)
	if err != nil {
		return nil, err
	}

	exporter, err := models.NewTaskExportStream(ctx, auth, filter)
	if err != nil {
		return nil, translateDomainError(err)
	}
	if strings.EqualFold(strings.TrimSpace(q.DescriptionFormat), "markdown") {
		exporter.DescriptionConverter = func(description string) string {
			markdown, convertErr := richtext.HTMLToMarkdown(description)
			if convertErr != nil {
				return description
			}
			return markdown
		}
	}

	filename := taskExportFilename(format, filter)
	contentType := "application/json; charset=utf-8"
	if format == models.TaskExportFormatCSV {
		contentType = "text/csv; charset=utf-8"
	}

	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer func() {
			if closeErr := exporter.Close(); closeErr != nil {
				log.Errorf("Could not close task export snapshot: %s", closeErr)
			}
		}()

		echoCtx := humaecho.Unwrap(hctx)
		response := (*echoCtx).Response()
		header := response.Header()
		header.Set("Content-Type", contentType)
		header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		header.Set("Cache-Control", "no-store")
		header.Set("X-Content-Type-Options", "nosniff")

		count, writeErr := exporter.WriteTo(response, format)
		if writeErr != nil {
			// Headers and possibly part of the archive are already on the wire.
			// Log the failure; the transaction snapshot rollback closes the read.
			log.Errorf("Task export %s failed after %d rows: %s", filename, count, writeErr)
			return
		}
		log.Debugf("Task export %s completed with %d rows", filename, count)
	}}, nil
}

func resolveTaskExportFormat(queryFormat, accept string) (models.TaskExportFormat, error) {
	if strings.TrimSpace(queryFormat) != "" {
		return models.ParseTaskExportFormat(queryFormat)
	}

	accept = strings.ToLower(accept)
	switch {
	case strings.Contains(accept, "application/json") || strings.Contains(accept, "+json"):
		return models.TaskExportFormatJSON, nil
	case strings.Contains(accept, "text/csv") || strings.Contains(accept, "application/csv"):
		return models.TaskExportFormatCSV, nil
	default:
		return models.TaskExportFormatCSV, nil
	}
}

func buildTaskExportFilter(ctx context.Context, q TaskExportQuery, pathProjectID int64) (models.TaskExportFilter, error) {
	filter := models.TaskExportFilter{}

	if pathProjectID > 0 {
		filter.ProjectIDs = []int64{pathProjectID}
	} else {
		projectIDs, err := taskExportProjectIDsFromRequest(ctx, q.ProjectIDs)
		if err != nil {
			return filter, huma.Error400BadRequest(err.Error())
		}
		filter.ProjectIDs = projectIDs
	}

	var err error
	createdFrom := firstNonEmpty(q.CreatedFrom, q.From)
	createdTo := firstNonEmpty(q.CreatedTo, q.To)
	if filter.CreatedFrom, err = models.ParseTaskExportTime(createdFrom, false); err != nil {
		return filter, huma.Error400BadRequest(err.Error())
	}
	if filter.CreatedTo, err = models.ParseTaskExportTime(createdTo, true); err != nil {
		return filter, huma.Error400BadRequest(err.Error())
	}
	if filter.DueFrom, err = models.ParseTaskExportTime(q.DueFrom, false); err != nil {
		return filter, huma.Error400BadRequest(err.Error())
	}
	if filter.DueTo, err = models.ParseTaskExportTime(q.DueTo, true); err != nil {
		return filter, huma.Error400BadRequest(err.Error())
	}
	if err := filter.Validate(); err != nil {
		return filter, huma.Error400BadRequest(err.Error())
	}
	return filter, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func taskExportProjectIDsFromRequest(ctx context.Context, bound []int64) ([]int64, error) {
	ids := append([]int64{}, bound...)

	if ec := humabridge.EchoContextFrom(ctx); ec != nil {
		query := (*ec).Request().URL.Query()
		for _, key := range []string{"project_ids", "project", "projects"} {
			for _, raw := range query[key] {
				for _, part := range strings.Split(raw, ",") {
					part = strings.TrimSpace(part)
					if part == "" {
						continue
					}
					id, err := strconv.ParseInt(part, 10, 64)
					if err != nil || id <= 0 {
						return nil, fmt.Errorf("project filter %q must contain numeric project ids", key)
					}
					ids = append(ids, id)
				}
			}
		}
	}

	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, fmt.Errorf("project filter must contain numeric project ids")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

func taskExportFilename(format models.TaskExportFormat, filter models.TaskExportFilter) string {
	timestamp := time.Now().UTC().Format("20060102-150405")
	scope := "all-projects"
	if len(filter.ProjectIDs) == 1 {
		scope = fmt.Sprintf("project-%d", filter.ProjectIDs[0])
	} else if len(filter.ProjectIDs) > 1 {
		scope = fmt.Sprintf("projects-%d", len(filter.ProjectIDs))
	}
	return fmt.Sprintf("vikunja-tasks-%s-%s.%s", scope, timestamp, format)
}
