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
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

type CustomFieldType string

const (
	CustomFieldTypeText   CustomFieldType = "text"
	CustomFieldTypeNumber CustomFieldType = "number"
	CustomFieldTypeSelect CustomFieldType = "select"
	CustomFieldTypeDate   CustomFieldType = "date"
)

const (
	MaxCustomFieldTitleLength = 250
	MaxCustomFieldTextLength  = 1000
)

// CustomField is a project-scoped schema definition for a task property.
type CustomField struct {
	// The unique, numeric id of this custom field.
	ID int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique, numeric id of this custom field."`
	// The project whose tasks use this field.
	ProjectID int64 `xorm:"bigint not null INDEX(cf_project_position)" json:"project_id" readOnly:"true" doc:"The id of the project that owns this field. Set from the URL on create."`
	// The field name shown in task details, tables and filters.
	Title string `xorm:"varchar(250) not null" json:"title" valid:"required,runelength(1|250)" minLength:"1" maxLength:"250" doc:"The human-readable field name."`
	// The value type. Types are immutable after creation because stored value columns differ.
	FieldType CustomFieldType `xorm:"varchar(32) not null" json:"type" enum:"text,number,select,date" doc:"The field value type: text, number, select or date."`
	// The ordering of the field in project forms and table columns.
	Position int64 `xorm:"bigint not null default 0 INDEX(cf_project_position)" json:"position" doc:"The field position; lower values appear first."`
	// Select options. The list is empty for text, number and date fields.
	Options []*CustomFieldOption `xorm:"-" json:"options" doc:"The dropdown options for a select field. Ignored for other field types."`

	CreatedByID int64      `xorm:"bigint not null" json:"-"`
	CreatedBy   *user.User `xorm:"-" json:"created_by" readOnly:"true" doc:"The user who created the field."`

	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When the field was created."`
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"When the field definition was last changed."`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// TableName returns the custom fields table name.
func (*CustomField) TableName() string {
	return "custom_fields"
}

func (t CustomFieldType) Valid() bool {
	switch t {
	case CustomFieldTypeText, CustomFieldTypeNumber, CustomFieldTypeSelect, CustomFieldTypeDate:
		return true
	default:
		return false
	}
}

// CustomFieldOption is one stable dropdown choice. Task values reference its id,
// while TaskCustomFieldValue.TextValue keeps the current label as a display snapshot.
type CustomFieldOption struct {
	// The unique, numeric id of this option.
	ID int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique, numeric id of this option."`
	// The custom field this option belongs to.
	FieldID int64 `xorm:"bigint not null index(cf_option_field) unique(cf_option_field_title)" json:"field_id" readOnly:"true" doc:"The id of the owning custom field."`
	// The option label. Renaming it updates existing task values through their stable option reference.
	Title string `xorm:"varchar(250) not null unique(cf_option_field_title)" json:"title" valid:"required,runelength(1|250)" minLength:"1" maxLength:"250" doc:"The option label."`
	// The option order in dropdowns and option-ordered sorting.
	Position int64 `xorm:"bigint not null default 0" json:"position" doc:"The option position; lower values appear first."`

	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When the option was created."`
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"When the option was last renamed or reordered."`
}

// TableName returns the custom field options table name.
func (*CustomFieldOption) TableName() string {
	return "custom_field_options"
}

// TaskCustomFieldValue is the one stored value of a task for one project field.
type TaskCustomFieldValue struct {
	// The unique, numeric id of the value row.
	ID int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique, numeric id of this value row."`
	// The task carrying the value.
	TaskID int64 `xorm:"bigint not null unique(cf_value_task_field) INDEX(cf_value_task)" json:"task_id" readOnly:"true" doc:"The id of the task."`
	// The field definition this value belongs to.
	FieldID int64 `xorm:"bigint not null unique(cf_value_task_field) index(cf_value_field_text) index(cf_value_field_number) index(cf_value_field_date) index(cf_value_field_option)" json:"field_id" doc:"The id of the custom field."`
	// Denormalized project id for scoped queries and cleanup.
	ProjectID int64 `xorm:"bigint not null INDEX(cf_value_project)" json:"-"`

	// Text value for text fields and the current/legacy label for select fields.
	TextValue *string `xorm:"varchar(1000) null 'text_value' index(cf_value_field_text)" json:"text_value,omitempty" doc:"The text value. For select fields this is the option label snapshot."`
	// Numeric value for number fields.
	NumberValue *float64 `xorm:"DOUBLE null 'number_value' index(cf_value_field_number)" json:"number_value,omitempty" doc:"The numeric value."`
	// Date value for date fields, normalized to UTC midnight.
	DateValue *time.Time `xorm:"DATETIME null 'date_value' index(cf_value_field_date)" json:"date_value,omitempty" doc:"The date value as an RFC 3339 timestamp."`
	// Stable selected option id for select fields. Zero means the row preserves a removed option's old label in text_value.
	OptionID int64 `xorm:"bigint not null default 0 'option_id' index(cf_value_field_option)" json:"option_id,omitempty" doc:"The selected option id for a select field. Zero for a legacy value whose option was deleted."`

	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"When the value was first saved."`
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"When the value was last changed."`

	Field        *CustomField       `xorm:"-" json:"field,omitempty" readOnly:"true" doc:"The field definition, when loaded."`
	Option       *CustomFieldOption `xorm:"-" json:"option,omitempty" readOnly:"true" doc:"The selected option, when it still exists."`
	DisplayValue string             `xorm:"-" json:"display_value" readOnly:"true" doc:"A ready-to-show representation of the value, including legacy select labels."`
}

// TableName returns the task custom field values table name.
func (*TaskCustomFieldValue) TableName() string {
	return "task_custom_field_values"
}

// TaskCustomFieldValueInput is one value submitted to the task value endpoint.
type TaskCustomFieldValueInput struct {
	FieldID     int64      `json:"field_id" doc:"The custom field id."`
	TextValue   *string    `json:"text_value,omitempty" doc:"The text value for a text field or a select label supplied by a client."`
	NumberValue *float64   `json:"number_value,omitempty" doc:"The number value for a number field."`
	DateValue   *time.Time `json:"date_value,omitempty" doc:"The date value for a date field."`
	OptionID    *int64     `json:"option_id,omitempty" doc:"The selected option id for a select field."`
	Clear       bool       `json:"clear,omitempty" doc:"When true, remove the task's value for this field."`
}

// SetTaskCustomFieldValuesRequest replaces the supplied field values for one task.
type SetTaskCustomFieldValuesRequest struct {
	Values []*TaskCustomFieldValueInput `json:"values" doc:"The field values to upsert or clear."`
}

// TaskCustomFieldValueSet is the response of the task value write endpoint.
type TaskCustomFieldValueSet struct {
	Values []*TaskCustomFieldValue `json:"values" doc:"The task's complete custom field values after the write."`
}

// CustomFieldUsage describes how many tasks a field deletion would affect.
type CustomFieldUsage struct {
	FieldID    int64 `json:"field_id" readOnly:"true" doc:"The custom field id."`
	TaskCount  int64 `json:"task_count" readOnly:"true" doc:"Distinct non-trashed tasks with a value for this field."`
	ValueCount int64 `json:"value_count" readOnly:"true" doc:"Total stored value rows for this field, including rows on trashed tasks."`
}

// ErrCustomFieldDoesNotExist is returned when a custom field id cannot be loaded.
type ErrCustomFieldDoesNotExist struct {
	ID int64
}

// IsErrCustomFieldDoesNotExist reports whether err is ErrCustomFieldDoesNotExist.
func IsErrCustomFieldDoesNotExist(err error) bool {
	_, ok := err.(ErrCustomFieldDoesNotExist)
	return ok
}

func (err ErrCustomFieldDoesNotExist) Error() string {
	return fmt.Sprintf("Custom field does not exist [ID: %d]", err.ID)
}

// ErrCodeCustomFieldDoesNotExist is the stable Vikunja error code.
const ErrCodeCustomFieldDoesNotExist = 20001

// HTTPError maps the domain error to a 404 response.
func (err ErrCustomFieldDoesNotExist) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusNotFound,
		Code:     ErrCodeCustomFieldDoesNotExist,
		Message:  "This custom field does not exist.",
	}
}

// ErrCustomFieldOptionDoesNotExist is returned when a submitted option is missing.
type ErrCustomFieldOptionDoesNotExist struct {
	OptionID int64
	FieldID  int64
}

// IsErrCustomFieldOptionDoesNotExist reports whether err is this error.
func IsErrCustomFieldOptionDoesNotExist(err error) bool {
	_, ok := err.(ErrCustomFieldOptionDoesNotExist)
	return ok
}

func (err ErrCustomFieldOptionDoesNotExist) Error() string {
	return fmt.Sprintf("Custom field option does not exist [FieldID: %d, OptionID: %d]", err.FieldID, err.OptionID)
}

// ErrCodeCustomFieldOptionDoesNotExist is the stable Vikunja error code.
const ErrCodeCustomFieldOptionDoesNotExist = 20002

// HTTPError maps the domain error to a 422 response.
func (err ErrCustomFieldOptionDoesNotExist) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusUnprocessableEntity,
		Code:     ErrCodeCustomFieldOptionDoesNotExist,
		Message:  "One of the selected dropdown options does not belong to this field.",
	}
}

func normalizeCustomField(cf *CustomField) error {
	cf.Title = strings.TrimSpace(cf.Title)
	if cf.Title == "" || utf8.RuneCountInString(cf.Title) > MaxCustomFieldTitleLength {
		return InvalidFieldErrorWithMessage([]string{"title"}, fmt.Sprintf("The field title must be between 1 and %d characters long.", MaxCustomFieldTitleLength))
	}
	if !cf.FieldType.Valid() {
		return InvalidFieldErrorWithMessage([]string{"type"}, "The field type must be one of text, number, select or date.")
	}

	seenOptions := make(map[string]struct{}, len(cf.Options))
	for i, option := range cf.Options {
		if option == nil {
			return InvalidFieldErrorWithMessage([]string{"options"}, "Dropdown options must not be empty.")
		}
		option.Title = strings.TrimSpace(option.Title)
		if option.Title == "" || utf8.RuneCountInString(option.Title) > MaxCustomFieldTitleLength {
			return InvalidFieldErrorWithMessage([]string{"options"}, fmt.Sprintf("Each option title must be between 1 and %d characters long.", MaxCustomFieldTitleLength))
		}
		key := strings.ToLower(option.Title)
		if _, exists := seenOptions[key]; exists {
			return InvalidFieldErrorWithMessage([]string{"options"}, "Dropdown option titles must be unique.")
		}
		seenOptions[key] = struct{}{}
		if option.Position == 0 {
			option.Position = int64(i+1) * 1024
		}
	}

	if cf.FieldType != CustomFieldTypeSelect && len(cf.Options) > 0 {
		// Keep the wire shape forgiving; non-select fields never use options.
		cf.Options = nil
	}
	return nil
}

// GetCustomFieldByIDSimple loads only the field row.
func GetCustomFieldByIDSimple(s *xorm.Session, id int64) (*CustomField, error) {
	if id < 1 {
		return nil, ErrCustomFieldDoesNotExist{ID: id}
	}
	cf := &CustomField{}
	exists, err := s.ID(id).Get(cf)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrCustomFieldDoesNotExist{ID: id}
	}
	return cf, nil
}

// GetCustomFieldByID loads a field with its options and creator.
func GetCustomFieldByID(s *xorm.Session, id int64) (*CustomField, error) {
	cf, err := GetCustomFieldByIDSimple(s, id)
	if err != nil {
		return nil, err
	}
	if err := loadCustomFieldOptions(s, cf); err != nil {
		return nil, err
	}
	if cf.CreatedByID != 0 {
		creator, err := user.GetUserByID(s, cf.CreatedByID)
		if err == nil {
			cf.CreatedBy = creator
		}
	}
	return cf, nil
}

func loadCustomFieldOptions(s *xorm.Session, cf *CustomField) error {
	options := []*CustomFieldOption{}
	if err := s.Where("field_id = ?", cf.ID).OrderBy("position ASC, id ASC").Find(&options); err != nil {
		return err
	}
	cf.Options = options
	return nil
}

// GetCustomFieldsForProject returns all fields in a project in display order.
func GetCustomFieldsForProject(s *xorm.Session, projectID int64) ([]*CustomField, error) {
	fields := []*CustomField{}
	if projectID < 1 {
		return fields, nil
	}
	if err := s.Where("project_id = ?", projectID).OrderBy("position ASC, id ASC").Find(&fields); err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		return fields, nil
	}

	fieldIDs := make([]int64, 0, len(fields))
	for _, field := range fields {
		fieldIDs = append(fieldIDs, field.ID)
	}
	options := []*CustomFieldOption{}
	if err := s.In("field_id", fieldIDs).OrderBy("position ASC, id ASC").Find(&options); err != nil {
		return nil, err
	}
	optionsByField := make(map[int64][]*CustomFieldOption, len(fields))
	for _, option := range options {
		optionsByField[option.FieldID] = append(optionsByField[option.FieldID], option)
	}
	for _, field := range fields {
		field.Options = optionsByField[field.ID]
		if field.Options == nil {
			field.Options = []*CustomFieldOption{}
		}
	}
	return fields, nil
}

// CanRead checks project read access and returns the caller's project permission.
func (cf *CustomField) CanRead(s *xorm.Session, a web.Auth) (bool, int, error) {
	loaded, err := GetCustomFieldByIDSimple(s, cf.ID)
	if err != nil {
		return false, 0, err
	}
	*cf = *loaded
	return (&Project{ID: loaded.ProjectID}).CanRead(s, a)
}

// CanCreate requires project admin because the schema affects every task and deletion has broad impact.
func (cf *CustomField) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	if cf.ProjectID < 1 {
		return false, ErrProjectDoesNotExist{ID: cf.ProjectID}
	}
	return (&Project{ID: cf.ProjectID}).IsAdmin(s, a)
}

// CanUpdate requires project admin.
func (cf *CustomField) CanUpdate(s *xorm.Session, a web.Auth) (bool, error) {
	loaded, err := GetCustomFieldByIDSimple(s, cf.ID)
	if err != nil {
		return false, err
	}
	cf.ProjectID = loaded.ProjectID
	return (&Project{ID: loaded.ProjectID}).IsAdmin(s, a)
}

// CanDelete requires project admin.
func (cf *CustomField) CanDelete(s *xorm.Session, a web.Auth) (bool, error) {
	loaded, err := GetCustomFieldByIDSimple(s, cf.ID)
	if err != nil {
		return false, err
	}
	cf.ProjectID = loaded.ProjectID
	return (&Project{ID: loaded.ProjectID}).IsAdmin(s, a)
}

// Create inserts a field and its options.
func (cf *CustomField) Create(s *xorm.Session, a web.Auth) error {
	doer, err := user.GetFromAuth(a)
	if err != nil {
		return err
	}
	if err := normalizeCustomField(cf); err != nil {
		return err
	}

	cf.ID = 0
	cf.CreatedByID = doer.ID
	cf.CreatedBy = doer
	if cf.Position == 0 {
		maxPosition, err := maxCustomFieldPosition(s, cf.ProjectID)
		if err != nil {
			return err
		}
		cf.Position = maxPosition + 1024
	}

	if _, err := s.Insert(cf); err != nil {
		return err
	}

	for i, option := range cf.Options {
		option.ID = 0
		option.FieldID = cf.ID
		if option.Position == 0 {
			option.Position = int64(i+1) * 1024
		}
		if _, err := s.Insert(option); err != nil {
			return err
		}
	}

	return cf.ReadOne(s, a)
}

func maxCustomFieldPosition(s *xorm.Session, projectID int64) (int64, error) {
	var maxPosition struct {
		Max int64 `xorm:"max_position"`
	}
	_, err := s.SQL("SELECT COALESCE(MAX(position), 0) AS max_position FROM custom_fields WHERE project_id = ?", projectID).Get(&maxPosition)
	return maxPosition.Max, err
}

// ReadAll lists fields for the project carried by cf.ProjectID.
func (cf *CustomField) ReadAll(s *xorm.Session, a web.Auth, search string, page int, perPage int) (result interface{}, resultCount int, totalItems int64, err error) {
	canRead, _, err := (&Project{ID: cf.ProjectID}).CanRead(s, a)
	if err != nil {
		return nil, 0, 0, err
	}
	if !canRead {
		return nil, 0, 0, ErrGenericForbidden{}
	}

	fields, err := GetCustomFieldsForProject(s, cf.ProjectID)
	if err != nil {
		return nil, 0, 0, err
	}
	if strings.TrimSpace(search) != "" {
		q := strings.ToLower(strings.TrimSpace(search))
		filtered := make([]*CustomField, 0, len(fields))
		for _, field := range fields {
			if strings.Contains(strings.ToLower(field.Title), q) {
				filtered = append(filtered, field)
			}
		}
		fields = filtered
	}

	totalItems = int64(len(fields))
	limit, start := getLimitFromPageIndex(page, perPage)
	if limit > 0 && start < len(fields) {
		end := min(start+limit, len(fields))
		fields = fields[start:end]
	}
	return fields, len(fields), totalItems, nil
}

// ReadOne loads one field with options.
func (cf *CustomField) ReadOne(s *xorm.Session, _ web.Auth) error {
	loaded, err := GetCustomFieldByID(s, cf.ID)
	if err != nil {
		return err
	}
	*cf = *loaded
	return nil
}

// Update changes the field title/position and reconciles the option set.
func (cf *CustomField) Update(s *xorm.Session, _ web.Auth) error {
	existing, err := GetCustomFieldByID(s, cf.ID)
	if err != nil {
		return err
	}
	if cf.FieldType != "" && cf.FieldType != existing.FieldType {
		return InvalidFieldErrorWithMessage([]string{"type"}, "A custom field's type cannot be changed after creation.")
	}
	cf.FieldType = existing.FieldType
	cf.ProjectID = existing.ProjectID
	if err := normalizeCustomField(cf); err != nil {
		return err
	}

	if _, err := s.ID(cf.ID).Cols("title", "position", "field_type").Update(cf); err != nil {
		return err
	}

	existingOptions := make(map[int64]*CustomFieldOption, len(existing.Options))
	for _, option := range existing.Options {
		existingOptions[option.ID] = option
	}
	inputIDs := make(map[int64]struct{}, len(cf.Options))
	now := time.Now().UTC()

	for _, option := range cf.Options {
		if option.ID != 0 {
			old, ok := existingOptions[option.ID]
			if !ok || old.FieldID != cf.ID {
				return ErrCustomFieldOptionDoesNotExist{OptionID: option.ID, FieldID: cf.ID}
			}
			inputIDs[option.ID] = struct{}{}

			if _, err := s.ID(option.ID).Cols("title", "position").Update(option); err != nil {
				return err
			}
			if old.Title != option.Title {
				// Stable option ids make every referencing task follow the rename.
				// Update the display snapshot too so CSV and offline readers see the new label.
				if _, err := s.Table(&TaskCustomFieldValue{}).
					Where("field_id = ? AND option_id = ?", cf.ID, option.ID).
					Update(map[string]any{"text_value": option.Title, "updated": now}); err != nil {
					return err
				}
			}
			continue
		}

		option.FieldID = cf.ID
		option.ID = 0
		if _, err := s.Insert(option); err != nil {
			return err
		}
	}

	for _, old := range existing.Options {
		if _, kept := inputIDs[old.ID]; kept {
			continue
		}
		// Preserve the old label on task values instead of leaving an option id that no longer resolves.
		if _, err := s.Table(&TaskCustomFieldValue{}).
			Where("field_id = ? AND option_id = ?", cf.ID, old.ID).
			Update(map[string]any{"option_id": 0, "text_value": old.Title, "updated": now}); err != nil {
			return err
		}
		if _, err := s.ID(old.ID).Delete(&CustomFieldOption{}); err != nil {
			return err
		}
	}

	if err := updateProjectLastUpdated(s, &Project{ID: cf.ProjectID}); err != nil {
		return err
	}
	return cf.ReadOne(s, nil)
}

// Delete removes the field, its options and all task values.
func (cf *CustomField) Delete(s *xorm.Session, _ web.Auth) error {
	existing, err := GetCustomFieldByIDSimple(s, cf.ID)
	if err != nil {
		return err
	}
	cf.ProjectID = existing.ProjectID

	if _, err := s.Where("field_id = ?", cf.ID).Delete(&TaskCustomFieldValue{}); err != nil {
		return err
	}
	if _, err := s.Where("field_id = ?", cf.ID).Delete(&CustomFieldOption{}); err != nil {
		return err
	}
	if _, err := s.ID(cf.ID).Delete(&CustomField{}); err != nil {
		return err
	}
	return updateProjectLastUpdated(s, &Project{ID: cf.ProjectID})
}

// CountCustomFieldUsage returns distinct active tasks and all value rows for a field.
func CountCustomFieldUsage(s *xorm.Session, fieldID int64) (*CustomFieldUsage, error) {
	usage := &CustomFieldUsage{FieldID: fieldID}
	row := struct {
		TaskCount  int64 `xorm:"task_count"`
		ValueCount int64 `xorm:"value_count"`
	}{}
	_, err := s.SQL(`
SELECT COUNT(DISTINCT v.task_id) AS task_count,
       COUNT(*) AS value_count
FROM task_custom_field_values v
LEFT JOIN tasks t ON t.id = v.task_id AND t.deleted_at IS NULL
WHERE v.field_id = ?`, fieldID).Get(&row)
	if err != nil {
		return nil, err
	}
	usage.TaskCount = row.TaskCount
	usage.ValueCount = row.ValueCount
	return usage, nil
}

// CustomFieldValueDisplay renders a stored value for API/CSV output.
func CustomFieldValueDisplay(v *TaskCustomFieldValue) string {
	if v == nil {
		return ""
	}
	if v.Field != nil {
		switch v.Field.FieldType {
		case CustomFieldTypeText:
			if v.TextValue != nil {
				return *v.TextValue
			}
		case CustomFieldTypeNumber:
			if v.NumberValue != nil && !math.IsNaN(*v.NumberValue) && !math.IsInf(*v.NumberValue, 0) {
				return strconv.FormatFloat(*v.NumberValue, 'f', -1, 64)
			}
		case CustomFieldTypeDate:
			if v.DateValue != nil {
				return v.DateValue.UTC().Format("2006-01-02")
			}
		case CustomFieldTypeSelect:
			if v.Option != nil && v.Option.Title != "" {
				return v.Option.Title
			}
			if v.TextValue != nil {
				return *v.TextValue
			}
		}
	}
	switch {
	case v.TextValue != nil:
		return *v.TextValue
	case v.NumberValue != nil:
		return strconv.FormatFloat(*v.NumberValue, 'f', -1, 64)
	case v.DateValue != nil:
		return v.DateValue.UTC().Format("2006-01-02")
	default:
		return ""
	}
}

// GetCustomFieldValuesForTasks loads and decorates values for the given tasks.
func GetCustomFieldValuesForTasks(s *xorm.Session, taskIDs []int64) (map[int64][]*TaskCustomFieldValue, error) {
	result := make(map[int64][]*TaskCustomFieldValue, len(taskIDs))
	if len(taskIDs) == 0 {
		return result, nil
	}

	values := []*TaskCustomFieldValue{}
	if err := s.In("task_id", taskIDs).OrderBy("field_id ASC, id ASC").Find(&values); err != nil {
		return nil, err
	}
	if len(values) == 0 {
		for _, taskID := range taskIDs {
			result[taskID] = []*TaskCustomFieldValue{}
		}
		return result, nil
	}

	fieldIDs := make([]int64, 0, len(values))
	optionIDs := make([]int64, 0, len(values))
	seenFields := make(map[int64]struct{})
	seenOptions := make(map[int64]struct{})
	for _, value := range values {
		if _, ok := seenFields[value.FieldID]; !ok {
			seenFields[value.FieldID] = struct{}{}
			fieldIDs = append(fieldIDs, value.FieldID)
		}
		if value.OptionID != 0 {
			if _, ok := seenOptions[value.OptionID]; !ok {
				seenOptions[value.OptionID] = struct{}{}
				optionIDs = append(optionIDs, value.OptionID)
			}
		}
	}

	fields := []*CustomField{}
	if err := s.In("id", fieldIDs).Find(&fields); err != nil {
		return nil, err
	}
	fieldByID := make(map[int64]*CustomField, len(fields))
	for _, field := range fields {
		fieldByID[field.ID] = field
	}

	options := []*CustomFieldOption{}
	if len(optionIDs) > 0 {
		if err := s.In("id", optionIDs).Find(&options); err != nil {
			return nil, err
		}
	}
	optionByID := make(map[int64]*CustomFieldOption, len(options))
	for _, option := range options {
		optionByID[option.ID] = option
	}

	for _, value := range values {
		value.Field = fieldByID[value.FieldID]
		if value.OptionID != 0 {
			value.Option = optionByID[value.OptionID]
		}
		value.DisplayValue = CustomFieldValueDisplay(value)
		result[value.TaskID] = append(result[value.TaskID], value)
	}

	for taskID, taskValues := range result {
		if len(taskValues) == 0 {
			result[taskID] = []*TaskCustomFieldValue{}
			continue
		}
		// Sort by field position while retaining the stable field id as a tie-breaker.
		for i := 0; i < len(taskValues); i++ {
			for j := i + 1; j < len(taskValues); j++ {
				a, b := taskValues[i], taskValues[j]
				aPos, bPos := int64(0), int64(0)
				if a.Field != nil {
					aPos = a.Field.Position
				}
				if b.Field != nil {
					bPos = b.Field.Position
				}
				if aPos > bPos || (aPos == bPos && a.FieldID > b.FieldID) {
					taskValues[i], taskValues[j] = taskValues[j], taskValues[i]
				}
			}
		}
		result[taskID] = taskValues
	}
	for _, taskID := range taskIDs {
		if _, ok := result[taskID]; !ok {
			result[taskID] = []*TaskCustomFieldValue{}
		}
	}
	return result, nil
}

func addCustomFieldValuesToTasks(s *xorm.Session, taskMap map[int64]*Task) error {
	taskIDs := make([]int64, 0, len(taskMap))
	for id := range taskMap {
		taskIDs = append(taskIDs, id)
	}
	valuesByTask, err := GetCustomFieldValuesForTasks(s, taskIDs)
	if err != nil {
		return err
	}
	for id, task := range taskMap {
		task.CustomFields = valuesByTask[id]
		if len(task.CustomFields) == 0 {
			task.CustomFields = nil
		}
	}
	return nil
}

// SetTaskCustomFieldValues validates and upserts the submitted values in one transaction.
func SetTaskCustomFieldValues(s *xorm.Session, a web.Auth, taskID int64, inputs []*TaskCustomFieldValueInput) (*TaskCustomFieldValueSet, error) {
	task, err := GetTaskByIDSimple(s, taskID)
	if err != nil {
		return nil, err
	}
	fields, err := GetCustomFieldsForProject(s, task.ProjectID)
	if err != nil {
		return nil, err
	}
	fieldByID := make(map[int64]*CustomField, len(fields))
	for _, field := range fields {
		fieldByID[field.ID] = field
	}

	submittedFields := make(map[int64]struct{}, len(inputs))
	now := time.Now().UTC()
	for _, input := range inputs {
		if input == nil {
			return nil, InvalidFieldErrorWithMessage([]string{"values"}, "Custom field values must not contain null entries.")
		}
		if _, duplicate := submittedFields[input.FieldID]; duplicate {
			return nil, InvalidFieldErrorWithMessage([]string{"values"}, "A custom field was submitted more than once.")
		}
		submittedFields[input.FieldID] = struct{}{}

		field, ok := fieldByID[input.FieldID]
		if !ok {
			return nil, ErrCustomFieldDoesNotExist{ID: input.FieldID}
		}
		if err := upsertTaskCustomFieldValue(s, &task, field, input, now); err != nil {
			return nil, err
		}
	}

	if err := updateTaskLastUpdated(s, &Task{ID: taskID}); err != nil {
		return nil, err
	}
	if err := updateProjectByTaskID(s, taskID); err != nil {
		return nil, err
	}
	if err := triggerTaskUpdatedEventForTaskID(s, a, taskID); err != nil {
		return nil, err
	}

	valuesByTask, err := GetCustomFieldValuesForTasks(s, []int64{taskID})
	if err != nil {
		return nil, err
	}
	return &TaskCustomFieldValueSet{Values: valuesByTask[taskID]}, nil
}

func upsertTaskCustomFieldValue(s *xorm.Session, task *Task, field *CustomField, input *TaskCustomFieldValueInput, now time.Time) error {
	existing := &TaskCustomFieldValue{}
	hasExisting, err := s.Where("task_id = ? AND field_id = ?", task.ID, field.ID).Get(existing)
	if err != nil {
		return err
	}

	clear := input.Clear
	row := &TaskCustomFieldValue{
		TaskID:    task.ID,
		FieldID:   field.ID,
		ProjectID: task.ProjectID,
	}

	switch field.FieldType {
	case CustomFieldTypeText:
		if input.TextValue == nil {
			clear = true
		} else {
			value := strings.TrimSpace(*input.TextValue)
			if utf8.RuneCountInString(value) > MaxCustomFieldTextLength {
				return InvalidFieldErrorWithMessage([]string{"text_value"}, fmt.Sprintf("Text values may be at most %d characters long.", MaxCustomFieldTextLength))
			}
			row.TextValue = &value
		}
	case CustomFieldTypeNumber:
		if input.NumberValue == nil {
			clear = true
		} else {
			value := *input.NumberValue
			if math.IsNaN(value) || math.IsInf(value, 0) {
				return InvalidFieldErrorWithMessage([]string{"number_value"}, "Number values must be finite.")
			}
			row.NumberValue = &value
		}
	case CustomFieldTypeDate:
		if input.DateValue == nil {
			clear = true
		} else {
			date := input.DateValue.UTC()
			date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
			row.DateValue = &date
		}
	case CustomFieldTypeSelect:
		if input.OptionID == nil || *input.OptionID == 0 {
			if input.TextValue != nil && strings.TrimSpace(*input.TextValue) != "" {
				// The API accepts a label only when it matches an active option; task forms always send an id.
				matched := false
				for _, option := range field.Options {
					if strings.EqualFold(option.Title, strings.TrimSpace(*input.TextValue)) {
						row.OptionID = option.ID
						label := option.Title
						row.TextValue = &label
						matched = true
						break
					}
				}
				if !matched {
					return InvalidFieldErrorWithMessage([]string{"option_id"}, "The selected dropdown option does not exist.")
				}
			} else {
				clear = true
			}
		} else {
			var selected *CustomFieldOption
			for _, option := range field.Options {
				if option.ID == *input.OptionID {
					selected = option
					break
				}
			}
			if selected == nil {
				return ErrCustomFieldOptionDoesNotExist{OptionID: *input.OptionID, FieldID: field.ID}
			}
			row.OptionID = selected.ID
			label := selected.Title
			row.TextValue = &label
		}
	default:
		return InvalidFieldErrorWithMessage([]string{"type"}, "Unknown custom field type.")
	}

	if clear {
		if hasExisting {
			_, err := s.ID(existing.ID).Delete(&TaskCustomFieldValue{})
			return err
		}
		return nil
	}

	if hasExisting {
		row.ID = existing.ID
		_, err := s.ID(existing.ID).Table(&TaskCustomFieldValue{}).Update(map[string]any{
			"project_id":   row.ProjectID,
			"text_value":   row.TextValue,
			"number_value": row.NumberValue,
			"date_value":   row.DateValue,
			"option_id":    row.OptionID,
			"updated":      now,
		})
		return err
	}
	_, err = s.Insert(row)
	return err
}

// customFieldReferencePattern is the stable filter/sort name for a field id.
const customFieldReferencePrefix = "custom_field_"

func parseCustomFieldReference(name string) (int64, bool) {
	if !strings.HasPrefix(name, customFieldReferencePrefix) {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(name, customFieldReferencePrefix), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

func customValueAlias(fieldID int64) string {
	return fmt.Sprintf("cfv_%d", fieldID)
}
