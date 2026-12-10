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

package models

import (
	"strings"

	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// ProjectTemplateInstantiation is the request/result object for creating a
// project from a project template.
type ProjectTemplateInstantiation struct {
	// The template id from the URL.
	TemplateID int64 `json:"-" param:"id"`
	// Optional title override. When omitted, the template's captured project title is used.
	Title string `json:"title,omitempty" minLength:"1" maxLength:"250" doc:"Overrides the project title from the template."`
	// Optional description override.
	Description string `json:"description,omitempty" doc:"Overrides the project description from the template."`
	// Optional color override, with or without a leading #.
	HexColor string `json:"hex_color,omitempty" maxLength:"7" doc:"Overrides the project color from the template."`
	// Optional parent project. A nonzero id requires write access to that parent.
	ParentProjectID *int64 `json:"parent_project_id,omitempty" doc:"The parent project for the new project. Omit for a top-level project."`

	// The newly created independent project.
	Project *Project `json:"project,omitempty" readOnly:"true" doc:"The project created from the template."`
	// The labels recreated as part of the template structure.
	Labels []*Label `json:"labels,omitempty" readOnly:"true" doc:"The label definitions created for the new project structure."`

	template *ProjectTemplate `xorm:"-" json:"-"`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// CanCreate allows any authenticated user to use a stored template. When a
// parent is supplied, the caller also needs write access to that parent.
func (i *ProjectTemplateInstantiation) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, nil
	}
	template, err := GetProjectTemplateByID(s, i.TemplateID)
	if err != nil {
		return false, err
	}
	i.template = template

	if i.ParentProjectID != nil && *i.ParentProjectID != 0 {
		parent := &Project{ID: *i.ParentProjectID}
		return parent.CanWrite(s, a)
	}
	return true, nil
}

// Create instantiates the template in one caller-managed transaction.
func (i *ProjectTemplateInstantiation) Create(s *xorm.Session, a web.Auth) error {
	project, labels, err := InstantiateProjectTemplate(s, i.template, i, a)
	if err != nil {
		return err
	}
	i.Project = project
	i.Labels = labels
	return nil
}

// InstantiateProjectTemplate copies a snapshot into brand-new database rows.
// The resulting project has no foreign-key or identifier dependency on the
// template or the source project. All writes participate in the caller's
// transaction, so a failure rolls back the complete project.
func InstantiateProjectTemplate(s *xorm.Session, template *ProjectTemplate, request *ProjectTemplateInstantiation, a web.Auth) (*Project, []*Label, error) {
	if template == nil {
		return nil, nil, ErrProjectTemplateDoesNotExist{}
	}
	if err := ValidateProjectTemplateSnapshot(&template.Snapshot); err != nil {
		return nil, nil, err
	}

	snapshot := template.Snapshot
	title := strings.TrimSpace(request.Title)
	if title == "" {
		title = strings.TrimSpace(snapshot.Project.Title)
	}
	if title == "" {
		title = template.Title
	}
	description := request.Description
	if description == "" {
		description = snapshot.Project.Description
	}
	hexColor := request.HexColor
	if strings.TrimSpace(hexColor) == "" {
		hexColor = snapshot.Project.HexColor
	}

	project := &Project{
		Title:           title,
		Description:     description,
		HexColor:        hexColor,
		ParentProjectID: request.ParentProjectID,
	}
	if err := CreateProject(s, project, a, false, false); err != nil {
		return nil, nil, err
	}

	createdLabels := make([]*Label, 0, len(snapshot.Labels))
	for _, spec := range snapshot.Labels {
		label := &Label{
			Title:       spec.Title,
			Description: spec.Description,
			HexColor:    spec.HexColor,
		}
		if err := label.Create(s, a); err != nil {
			return nil, nil, err
		}
		createdLabels = append(createdLabels, label)
	}

	if len(snapshot.Views) == 0 {
		if err := CreateDefaultViewsForProject(s, project, a, true, true); err != nil {
			return nil, nil, err
		}
	} else {
		for _, viewSnapshot := range snapshot.Views {
			view := &ProjectView{
				Title:                   viewSnapshot.Title,
				ProjectID:               project.ID,
				ViewKind:                viewSnapshot.ViewKind,
				Filter:                  viewSnapshot.Filter,
				Position:                viewSnapshot.Position,
				BucketConfigurationMode: viewSnapshot.BucketConfigurationMode,
				BucketConfiguration:     viewSnapshot.BucketConfiguration,
			}
			if err := createProjectView(s, view, a, false, false); err != nil {
				return nil, nil, err
			}

			bucketIDs := make(map[string]int64, len(viewSnapshot.Buckets))
			for _, bucketSnapshot := range viewSnapshot.Buckets {
				bucket := &Bucket{
					Title:         bucketSnapshot.Title,
					Limit:         bucketSnapshot.Limit,
					Position:      bucketSnapshot.Position,
					ProjectViewID: view.ID,
				}
				if err := bucket.Create(s, a); err != nil {
					return nil, nil, err
				}
				bucketIDs[bucketSnapshot.Key] = bucket.ID
			}

			defaultBucketID := bucketIDs[viewSnapshot.DefaultBucketKey]
			doneBucketID := bucketIDs[viewSnapshot.DoneBucketKey]
			if defaultBucketID != 0 || doneBucketID != 0 {
				view.DefaultBucketID = defaultBucketID
				view.DoneBucketID = doneBucketID
				if _, err := s.ID(view.ID).Cols("default_bucket_id", "done_bucket_id").Update(view); err != nil {
					return nil, nil, err
				}
			}
		}
	}

	if err := project.ReadOne(s, a); err != nil {
		return nil, nil, err
	}
	return project, createdLabels, nil
}
