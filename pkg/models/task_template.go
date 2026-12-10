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
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/utils"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

const MaxTaskTemplateLabels = 100

// TaskTemplateLabel is a label preselected by a task template.
type TaskTemplateLabel struct {
	// The label title.
	Title string `json:"title" minLength:"1" maxLength:"250" doc:"The label title to apply to the created task."`
	// The label description.
	Description string `json:"description,omitempty" doc:"The label description used when the label is created."`
	// The label color without a leading #.
	HexColor string `json:"hex_color,omitempty" maxLength:"7" doc:"The label color as a six-digit hex value, without the leading #."`
}

// TaskTemplate stores reusable task title, description and label presets.
type TaskTemplate struct {
	// The unique numeric id of the task template.
	ID int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique numeric id of the task template."`
	// The template name, used in pickers and management lists.
	Title string `xorm:"varchar(255) not null" json:"title" valid:"required,runelength(1|255)" minLength:"1" maxLength:"255" doc:"The name of the task template."`
	// The prefilled task description.
	Description string `xorm:"longtext null" json:"description" doc:"The description prefilled on tasks created from this template."`
	// The user who owns and may edit or delete the template.
	OwnerID int64 `xorm:"bigint not null index" json:"-"`
	// The owner user.
	CreatedBy *user.User `xorm:"-" json:"created_by" readOnly:"true" doc:"The user who created and owns the template."`
	// The labels prefilled on tasks created from this template.
	Labels []TaskTemplateLabel `xorm:"json null" json:"labels" doc:"The labels to apply to tasks created from this template."`
	// A timestamp when the template was created.
	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"A timestamp when the template was created."`
	// A timestamp when the template was last updated.
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"A timestamp when the template was last updated."`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// TableName returns the task_templates table name.
func (*TaskTemplate) TableName() string {
	return "task_templates"
}

// GetTaskTemplateByID loads a task template by its id.
func GetTaskTemplateByID(s *xorm.Session, id int64) (*TaskTemplate, error) {
	if id == 0 {
		return &TaskTemplate{}, ErrTaskTemplateDoesNotExist{TemplateID: id}
	}
	template := &TaskTemplate{}
	exists, err := s.ID(id).Get(template)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrTaskTemplateDoesNotExist{TemplateID: id}
	}
	return template, nil
}

// CanCreate allows every authenticated user to create a task template.
func (t *TaskTemplate) CanCreate(_ *xorm.Session, a web.Auth) (bool, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, nil
	}
	_, err := user.GetFromAuth(a)
	return err == nil, err
}

// Create inserts a task template.
func (t *TaskTemplate) Create(s *xorm.Session, a web.Auth) error {
	doer, err := user.GetFromAuth(a)
	if err != nil {
		return err
	}
	normalizeTaskTemplate(t)
	if err := ValidateTaskTemplate(t); err != nil {
		return err
	}

	t.ID = 0
	t.OwnerID = doer.ID
	t.CreatedBy = doer
	_, err = s.Insert(t)
	if err != nil {
		return err
	}
	return t.ReadOne(s, a)
}

// CanRead makes task templates readable by every authenticated user.
func (t *TaskTemplate) CanRead(s *xorm.Session, a web.Auth) (bool, int, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, 0, nil
	}
	existing, err := GetTaskTemplateByID(s, t.ID)
	if err != nil {
		return false, 0, err
	}
	*t = *existing
	maxPermission := int(PermissionRead)
	if templateOwnerCanManage(s, t.OwnerID, a) {
		maxPermission = int(PermissionAdmin)
	}
	return true, maxPermission, nil
}

// ReadOne loads the template and its owner.
func (t *TaskTemplate) ReadOne(s *xorm.Session, _ web.Auth) error {
	existing, err := GetTaskTemplateByID(s, t.ID)
	if err != nil {
		return err
	}
	*t = *existing
	return addTaskTemplateCreators(s, []*TaskTemplate{t})
}

// ReadAll returns all task templates.
func (t *TaskTemplate) ReadAll(s *xorm.Session, a web.Auth, search string, page int, perPage int) (result interface{}, resultCount int, totalItems int64, err error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return []*TaskTemplate{}, 0, 0, nil
	}
	if _, err = user.GetFromAuth(a); err != nil {
		return nil, 0, 0, err
	}

	cond := builder.NewCond()
	if strings.TrimSpace(search) != "" {
		cond = cond.And(db.MultiFieldSearch([]string{"title", "description"}, search))
	}

	limit, start := getLimitFromPageIndex(page, perPage)
	templates := []*TaskTemplate{}
	query := s.Where(cond).OrderBy("title ASC, id ASC")
	if limit > 0 {
		query = query.Limit(limit, start)
	}
	if err = query.Find(&templates); err != nil {
		return nil, 0, 0, err
	}
	if err = addTaskTemplateCreators(s, templates); err != nil {
		return nil, 0, 0, err
	}

	totalItems, err = s.Where(cond).Count(&TaskTemplate{})
	if err != nil {
		return nil, 0, 0, err
	}
	return templates, len(templates), totalItems, nil
}

// CanUpdate allows only the owner or an instance admin.
func (t *TaskTemplate) CanUpdate(s *xorm.Session, a web.Auth) (bool, error) {
	existing, err := GetTaskTemplateByID(s, t.ID)
	if err != nil {
		return false, err
	}
	return templateOwnerCanManage(s, existing.OwnerID, a), nil
}

// Update replaces the template fields.
func (t *TaskTemplate) Update(s *xorm.Session, _ web.Auth) error {
	normalizeTaskTemplate(t)
	if err := ValidateTaskTemplate(t); err != nil {
		return err
	}
	_, err := s.ID(t.ID).Cols("title", "description", "labels").Update(t)
	if err != nil {
		return err
	}
	return t.ReadOne(s, nil)
}

// CanDelete allows only the owner or an instance admin.
func (t *TaskTemplate) CanDelete(s *xorm.Session, a web.Auth) (bool, error) {
	existing, err := GetTaskTemplateByID(s, t.ID)
	if err != nil {
		return false, err
	}
	return templateOwnerCanManage(s, existing.OwnerID, a), nil
}

// Delete removes only the template. Tasks created from it keep their values and labels.
func (t *TaskTemplate) Delete(s *xorm.Session, _ web.Auth) error {
	_, err := s.ID(t.ID).Delete(&TaskTemplate{})
	return err
}

func normalizeTaskTemplate(t *TaskTemplate) {
	t.Title = strings.TrimSpace(t.Title)
	t.Description = strings.TrimSpace(t.Description)
	if t.Labels == nil {
		t.Labels = []TaskTemplateLabel{}
	}
	normalized := make([]TaskTemplateLabel, 0, len(t.Labels))
	seen := make(map[string]struct{}, len(t.Labels))
	for _, label := range t.Labels {
		label.Title = strings.TrimSpace(label.Title)
		label.HexColor = utils.NormalizeHex(label.HexColor)
		key := strings.ToLower(label.Title)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, label)
	}
	t.Labels = normalized
}

// ValidateTaskTemplate checks a task template before persistence.
func ValidateTaskTemplate(t *TaskTemplate) error {
	if t == nil || strings.TrimSpace(t.Title) == "" {
		return ErrInvalidData{Message: "Task template title cannot be empty."}
	}
	if len(t.Title) > 255 {
		return ErrInvalidData{Message: "Task template title may be at most 255 characters."}
	}
	if len(t.Labels) > MaxTaskTemplateLabels {
		return ErrTemplateSnapshotInvalid{Reason: "too many labels"}
	}
	for _, label := range t.Labels {
		if strings.TrimSpace(label.Title) == "" {
			return ErrTemplateSnapshotInvalid{Reason: "every label needs a title"}
		}
	}
	return nil
}
