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

	"xorm.io/builder"
	"xorm.io/xorm"
)

// TaskTemplateInstantiation is the request/result object for creating a task from a template.
type TaskTemplateInstantiation struct {
	// The template id from the URL.
	TemplateID int64 `json:"-" param:"id"`
	// The project in which the task should be created.
	ProjectID int64 `json:"project_id" minimum:"1" doc:"The numeric id of the project that will contain the task."`
	// Optional title override.
	Title string `json:"title,omitempty" minLength:"1" maxLength:"255" doc:"Overrides the template title."`
	// Optional description override.
	Description string `json:"description,omitempty" doc:"Overrides the template description."`

	// The created task with its labels.
	Task *Task `json:"task,omitempty" readOnly:"true" doc:"The task created from the template."`

	template *TaskTemplate `xorm:"-" json:"-"`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// CanCreate requires access to the template and write access to the target project.
func (i *TaskTemplateInstantiation) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, nil
	}
	template, err := GetTaskTemplateByID(s, i.TemplateID)
	if err != nil {
		return false, err
	}
	i.template = template

	project := &Project{ID: i.ProjectID}
	return project.CanWrite(s, a)
}

// Create creates the task and attaches the template labels.
func (i *TaskTemplateInstantiation) Create(s *xorm.Session, a web.Auth) error {
	task, err := InstantiateTaskTemplate(s, i.template, i, a)
	if err != nil {
		return err
	}
	i.Task = task
	return nil
}

// InstantiateTaskTemplate creates one independent task from a task template.
func InstantiateTaskTemplate(s *xorm.Session, template *TaskTemplate, request *TaskTemplateInstantiation, a web.Auth) (*Task, error) {
	if template == nil {
		return nil, ErrTaskTemplateDoesNotExist{}
	}
	normalizeTaskTemplate(template)
	if err := ValidateTaskTemplate(template); err != nil {
		return nil, err
	}
	if request.ProjectID < 1 {
		return nil, ErrIDCannotBeZero{}
	}

	title := strings.TrimSpace(request.Title)
	if title == "" {
		title = template.Title
	}
	description := request.Description
	if description == "" {
		description = template.Description
	}

	task := &Task{
		ProjectID:   request.ProjectID,
		Title:       title,
		Description: description,
	}
	if err := task.Create(s, a); err != nil {
		return nil, err
	}

	if len(template.Labels) > 0 {
		labels := make([]*Label, 0, len(template.Labels))
		for _, spec := range template.Labels {
			label, err := findOrCreateTemplateLabel(s, a, spec)
			if err != nil {
				return nil, err
			}
			labels = append(labels, label)
		}
		if err := task.UpdateTaskLabels(s, a, labels); err != nil {
			return nil, err
		}
	}

	if err := task.ReadOne(s, a); err != nil {
		return nil, err
	}
	return task, nil
}

func findOrCreateTemplateLabel(s *xorm.Session, a web.Auth, spec TaskTemplateLabel) (*Label, error) {
	visible, err := labelVisibleCond(s, a)
	if err != nil {
		return nil, err
	}
	existing := &Label{}
	exists, err := s.Table("labels").
		Where(builder.And(visible, builder.Eq{"labels.title": spec.Title})).
		OrderBy("labels.id ASC").
		Get(existing)
	if err != nil {
		return nil, err
	}
	if exists {
		return existing, nil
	}

	label := &Label{
		Title:       spec.Title,
		Description: spec.Description,
		HexColor:    spec.HexColor,
	}
	if err := label.Create(s, a); err != nil {
		return nil, err
	}
	return label, nil
}
