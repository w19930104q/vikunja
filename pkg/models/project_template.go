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
	"sort"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/utils"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

const (
	// ProjectTemplateSnapshotVersion is the supported snapshot format version.
	ProjectTemplateSnapshotVersion = 1
	// MaxProjectTemplateViews bounds the structural snapshot size.
	MaxProjectTemplateViews = 200
	// MaxProjectTemplateLabels bounds the number of label definitions in a snapshot.
	MaxProjectTemplateLabels = 500
	// MaxProjectTemplateSnapshotBytes bounds the serialized snapshot.
	MaxProjectTemplateSnapshotBytes = 1 << 20
)

// ProjectTemplateField describes a task or project field carried by a template.
// Vikunja's core task schema is fixed; this section keeps the field vocabulary
// explicit and gives future field extensions a portable place in the snapshot.
type ProjectTemplateField struct {
	// The stable machine key of the field, for example due_date or labels.
	Key string `json:"key" minLength:"1" maxLength:"100" doc:"The stable machine key of the field."`
	// The human-readable field name.
	Label string `json:"label" maxLength:"250" doc:"The human-readable field name."`
	// The field data type, such as text, richtext, date, number, labels or users.
	Type string `json:"type" maxLength:"50" doc:"The field data type."`
	// Whether the field must have a value when creating a task from the template.
	Required bool `json:"required,omitempty" doc:"Whether the field is required."`
}

// ProjectTemplateLabel is a portable label definition. Its database id is intentionally absent.
type ProjectTemplateLabel struct {
	// The label title.
	Title string `json:"title" minLength:"1" maxLength:"250" doc:"The label title."`
	// The label description.
	Description string `json:"description,omitempty" doc:"The label description."`
	// The label color without a leading #.
	HexColor string `json:"hex_color,omitempty" maxLength:"7" doc:"The label color as a six-digit hex value, without the leading #."`
}

// ProjectTemplateBucket is a portable kanban/list column definition.
type ProjectTemplateBucket struct {
	// A stable key used to remap default and done bucket references after instantiation.
	Key string `json:"key" minLength:"1" maxLength:"100" doc:"A stable snapshot-local key used to remap bucket references."`
	// The column title.
	Title string `json:"title" minLength:"1" maxLength:"250" doc:"The column title."`
	// The maximum number of tasks allowed in the column; 0 means unlimited.
	Limit int64 `json:"limit,omitempty" minimum:"0" doc:"The maximum number of tasks in the column; 0 means unlimited."`
	// The column position.
	Position float64 `json:"position,omitempty" doc:"The column position in ascending order."`
}

// ProjectTemplateView is a portable project view (list, gantt, table or kanban).
type ProjectTemplateView struct {
	// A stable key used to remap bucket references.
	Key string `json:"key" minLength:"1" maxLength:"100" doc:"A stable snapshot-local key for this view."`
	// The view title.
	Title string `json:"title" minLength:"1" maxLength:"250" doc:"The view title."`
	// The view kind.
	ViewKind ProjectViewKind `json:"view_kind" doc:"The view kind: list, gantt, table or kanban."`
	// The view position.
	Position float64 `json:"position,omitempty" doc:"The view position in ascending order."`
	// The filter used by the view.
	Filter *TaskCollection `json:"filter,omitempty" doc:"The filter configuration for the view."`
	// The kanban bucket configuration mode.
	BucketConfigurationMode BucketConfigurationModeKind `json:"bucket_configuration_mode,omitempty" doc:"The bucket configuration mode: none, manual or filter."`
	// Filter-mode bucket configuration.
	BucketConfiguration []*ProjectViewBucketConfiguration `json:"bucket_configuration,omitempty" doc:"The filter-generated bucket configuration."`
	// Manual columns belonging to the view.
	Buckets []ProjectTemplateBucket `json:"buckets,omitempty" doc:"The manual columns and their ordering."`
	// The key of the default bucket.
	DefaultBucketKey string `json:"default_bucket_key,omitempty" doc:"The snapshot key of the default bucket."`
	// The key of the done bucket.
	DoneBucketKey string `json:"done_bucket_key,omitempty" doc:"The snapshot key of the done bucket."`
}

// ProjectTemplateProject holds the portable project-level properties.
type ProjectTemplateProject struct {
	// The project title.
	Title string `json:"title" minLength:"1" maxLength:"250" doc:"The project title used when no override is supplied."`
	// The project description.
	Description string `json:"description,omitempty" doc:"The project description."`
	// The project color without a leading #.
	HexColor string `json:"hex_color,omitempty" maxLength:"7" doc:"The project color as a six-digit hex value, without the leading #."`
}

// ProjectTemplateSnapshot is the complete structural template saved from a project.
// It contains no source project, view, bucket or label database ids.
type ProjectTemplateSnapshot struct {
	// The snapshot format version.
	Version int `json:"version" doc:"The snapshot format version."`
	// Project-level properties.
	Project ProjectTemplateProject `json:"project" doc:"The portable project properties."`
	// The project views and their columns/filter configuration.
	Views []ProjectTemplateView `json:"views" doc:"The project's lists, boards and other views."`
	// Label definitions used by tasks in the source project.
	Labels []ProjectTemplateLabel `json:"labels" doc:"The label definitions to recreate."`
	// The field structure available to the template.
	Fields []ProjectTemplateField `json:"fields,omitempty" doc:"The field vocabulary and structure carried by the template."`
}

// ProjectTemplate is a reusable structural template for creating projects.
type ProjectTemplate struct {
	// The unique numeric id of the project template.
	ID int64 `xorm:"bigint autoincr not null unique pk" json:"id" readOnly:"true" doc:"The unique numeric id of the project template."`
	// The template name, shown in template pickers and management lists.
	Title string `xorm:"varchar(250) not null" json:"title" valid:"required,runelength(1|250)" minLength:"1" maxLength:"250" doc:"The name of the project template."`
	// An optional description of what the template contains.
	Description string `xorm:"longtext null" json:"description" doc:"A description of the template."`
	// The user who owns and may edit or delete the template.
	OwnerID int64 `xorm:"bigint not null index" json:"-"`
	// The owner user.
	CreatedBy *user.User `xorm:"-" json:"created_by" readOnly:"true" doc:"The user who created and owns the template."`
	// The source project from which the template was captured, when applicable.
	SourceProjectID int64 `xorm:"bigint null index" json:"source_project_id" readOnly:"true" doc:"The source project the template was captured from. This is provenance only; deleting the source project or template does not affect instantiated projects."`
	// The portable structural snapshot.
	Snapshot ProjectTemplateSnapshot `xorm:"json not null" json:"snapshot" doc:"The portable project structure: project properties, views, columns, labels and fields."`
	// A timestamp when the template was created.
	Created time.Time `xorm:"created not null" json:"created" readOnly:"true" doc:"A timestamp when the template was created."`
	// A timestamp when the template was last updated.
	Updated time.Time `xorm:"updated not null" json:"updated" readOnly:"true" doc:"A timestamp when the template was last updated."`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// TableName returns the project_templates table name.
func (*ProjectTemplate) TableName() string {
	return "project_templates"
}

// GetProjectTemplateByID loads a project template by its id.
func GetProjectTemplateByID(s *xorm.Session, id int64) (*ProjectTemplate, error) {
	if id == 0 {
		return &ProjectTemplate{}, ErrProjectTemplateDoesNotExist{TemplateID: id}
	}
	template := &ProjectTemplate{}
	exists, err := s.ID(id).Get(template)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrProjectTemplateDoesNotExist{TemplateID: id}
	}
	return template, nil
}

// CanCreate allows every authenticated user to create a template.
func (t *ProjectTemplate) CanCreate(_ *xorm.Session, a web.Auth) (bool, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, nil
	}
	_, err := user.GetFromAuth(a)
	return err == nil, err
}

// Create inserts a project template.
func (t *ProjectTemplate) Create(s *xorm.Session, a web.Auth) error {
	doer, err := user.GetFromAuth(a)
	if err != nil {
		return err
	}
	normalizeProjectTemplate(t)
	if err := ValidateProjectTemplateSnapshot(&t.Snapshot); err != nil {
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

// CanRead makes templates readable by every authenticated user. Owners and
// instance admins receive admin permission for the read response.
func (t *ProjectTemplate) CanRead(s *xorm.Session, a web.Auth) (bool, int, error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return false, 0, nil
	}
	existing, err := GetProjectTemplateByID(s, t.ID)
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
func (t *ProjectTemplate) ReadOne(s *xorm.Session, _ web.Auth) error {
	existing, err := GetProjectTemplateByID(s, t.ID)
	if err != nil {
		return err
	}
	*t = *existing
	return addProjectTemplateCreators(s, []*ProjectTemplate{t})
}

// ReadAll returns all templates visible to authenticated users.
func (t *ProjectTemplate) ReadAll(s *xorm.Session, a web.Auth, search string, page int, perPage int) (result interface{}, resultCount int, totalItems int64, err error) {
	if _, isLinkShare := a.(*LinkSharing); isLinkShare {
		return []*ProjectTemplate{}, 0, 0, nil
	}
	if _, err = user.GetFromAuth(a); err != nil {
		return nil, 0, 0, err
	}

	cond := builder.NewCond()
	if strings.TrimSpace(search) != "" {
		cond = cond.And(db.MultiFieldSearch([]string{"title", "description"}, search))
	}

	limit, start := getLimitFromPageIndex(page, perPage)
	templates := []*ProjectTemplate{}
	query := s.Where(cond).OrderBy("title ASC, id ASC")
	if limit > 0 {
		query = query.Limit(limit, start)
	}
	if err = query.Find(&templates); err != nil {
		return nil, 0, 0, err
	}
	if err = addProjectTemplateCreators(s, templates); err != nil {
		return nil, 0, 0, err
	}

	totalItems, err = s.Where(cond).Count(&ProjectTemplate{})
	if err != nil {
		return nil, 0, 0, err
	}
	return templates, len(templates), totalItems, nil
}

// CanUpdate allows only the owner or an instance admin.
func (t *ProjectTemplate) CanUpdate(s *xorm.Session, a web.Auth) (bool, error) {
	existing, err := GetProjectTemplateByID(s, t.ID)
	if err != nil {
		return false, err
	}
	return templateOwnerCanManage(s, existing.OwnerID, a), nil
}

// Update replaces the mutable template fields.
func (t *ProjectTemplate) Update(s *xorm.Session, _ web.Auth) error {
	normalizeProjectTemplate(t)
	if err := ValidateProjectTemplateSnapshot(&t.Snapshot); err != nil {
		return err
	}
	_, err := s.ID(t.ID).Cols("title", "description", "snapshot").Update(t)
	if err != nil {
		return err
	}
	return t.ReadOne(s, nil)
}

// CanDelete allows only the owner or an instance admin.
func (t *ProjectTemplate) CanDelete(s *xorm.Session, a web.Auth) (bool, error) {
	existing, err := GetProjectTemplateByID(s, t.ID)
	if err != nil {
		return false, err
	}
	return templateOwnerCanManage(s, existing.OwnerID, a), nil
}

// Delete removes only the template row. Instantiated projects own all copied rows.
func (t *ProjectTemplate) Delete(s *xorm.Session, _ web.Auth) error {
	_, err := s.ID(t.ID).Delete(&ProjectTemplate{})
	return err
}

func normalizeProjectTemplate(t *ProjectTemplate) {
	t.Title = strings.TrimSpace(t.Title)
	t.Description = strings.TrimSpace(t.Description)
	t.Snapshot.Project.Title = strings.TrimSpace(t.Snapshot.Project.Title)
	t.Snapshot.Project.HexColor = utils.NormalizeHex(t.Snapshot.Project.HexColor)
	for i := range t.Snapshot.Labels {
		t.Snapshot.Labels[i].Title = strings.TrimSpace(t.Snapshot.Labels[i].Title)
		t.Snapshot.Labels[i].HexColor = utils.NormalizeHex(t.Snapshot.Labels[i].HexColor)
	}
	for i := range t.Snapshot.Views {
		view := &t.Snapshot.Views[i]
		view.Title = strings.TrimSpace(view.Title)
		if view.Key == "" {
			view.Key = fmt.Sprintf("view-%d", i+1)
		}
		for j := range view.Buckets {
			bucket := &view.Buckets[j]
			bucket.Title = strings.TrimSpace(bucket.Title)
			if bucket.Key == "" {
				bucket.Key = fmt.Sprintf("bucket-%d", j+1)
			}
		}
	}
	if t.Snapshot.Version == 0 {
		t.Snapshot.Version = ProjectTemplateSnapshotVersion
	}
}

// ValidateProjectTemplateSnapshot checks the portable snapshot before persistence or instantiation.
func ValidateProjectTemplateSnapshot(snapshot *ProjectTemplateSnapshot) error {
	if snapshot == nil {
		return ErrTemplateSnapshotInvalid{Reason: "snapshot is required"}
	}
	if snapshot.Version != ProjectTemplateSnapshotVersion {
		return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("unsupported snapshot version %d", snapshot.Version)}
	}
	if strings.TrimSpace(snapshot.Project.Title) == "" {
		return ErrTemplateSnapshotInvalid{Reason: "project title is required"}
	}
	if len(snapshot.Views) > MaxProjectTemplateViews {
		return ErrTemplateSnapshotInvalid{Reason: "too many views"}
	}
	if len(snapshot.Labels) > MaxProjectTemplateLabels {
		return ErrTemplateSnapshotInvalid{Reason: "too many labels"}
	}

	seenViews := make(map[string]struct{}, len(snapshot.Views))
	for _, view := range snapshot.Views {
		if strings.TrimSpace(view.Title) == "" {
			return ErrTemplateSnapshotInvalid{Reason: "every view needs a title"}
		}
		switch view.ViewKind {
		case ProjectViewKindList, ProjectViewKindGantt, ProjectViewKindTable, ProjectViewKindKanban:
		default:
			return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("unknown view kind %d", view.ViewKind)}
		}
		if view.Key == "" {
			return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("view %q needs a key", view.Title)}
		}
		if _, exists := seenViews[view.Key]; exists {
			return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("duplicate view key %q", view.Key)}
		}
		seenViews[view.Key] = struct{}{}

		seenBuckets := make(map[string]struct{}, len(view.Buckets))
		for _, bucket := range view.Buckets {
			if strings.TrimSpace(bucket.Title) == "" {
				return ErrTemplateSnapshotInvalid{Reason: "every bucket needs a title"}
			}
			if bucket.Key == "" {
				return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("bucket %q needs a key", bucket.Title)}
			}
			if _, exists := seenBuckets[bucket.Key]; exists {
				return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("duplicate bucket key %q in view %q", bucket.Key, view.Key)}
			}
			seenBuckets[bucket.Key] = struct{}{}
		}
		if view.DefaultBucketKey != "" {
			if _, ok := seenBuckets[view.DefaultBucketKey]; !ok {
				return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("default bucket %q is missing", view.DefaultBucketKey)}
			}
		}
		if view.DoneBucketKey != "" {
			if _, ok := seenBuckets[view.DoneBucketKey]; !ok {
				return ErrTemplateSnapshotInvalid{Reason: fmt.Sprintf("done bucket %q is missing", view.DoneBucketKey)}
			}
		}
	}

	seenLabels := make(map[string]struct{}, len(snapshot.Labels))
	for _, label := range snapshot.Labels {
		title := strings.ToLower(strings.TrimSpace(label.Title))
		if title == "" {
			return ErrTemplateSnapshotInvalid{Reason: "every label needs a title"}
		}
		seenLabels[title] = struct{}{}
	}
	return nil
}

func defaultProjectTemplateFields() []ProjectTemplateField {
	return []ProjectTemplateField{
		{Key: "title", Label: "Title", Type: "text", Required: true},
		{Key: "description", Label: "Description", Type: "richtext"},
		{Key: "due_date", Label: "Due date", Type: "date"},
		{Key: "start_date", Label: "Start date", Type: "date"},
		{Key: "end_date", Label: "End date", Type: "date"},
		{Key: "priority", Label: "Priority", Type: "number"},
		{Key: "percent_done", Label: "Progress", Type: "number"},
		{Key: "repeat_after", Label: "Repeat", Type: "duration"},
		{Key: "labels", Label: "Labels", Type: "labels"},
		{Key: "assignees", Label: "Assignees", Type: "users"},
		{Key: "hex_color", Label: "Color", Type: "color"},
	}
}

// BuildProjectTemplateSnapshot captures the portable structure of an existing project.
func BuildProjectTemplateSnapshot(s *xorm.Session, projectID int64) (*ProjectTemplateSnapshot, error) {
	project, err := GetProjectSimpleByID(s, projectID)
	if err != nil {
		return nil, err
	}

	snapshot := &ProjectTemplateSnapshot{
		Version: ProjectTemplateSnapshotVersion,
		Project: ProjectTemplateProject{
			Title:       project.Title,
			Description: project.Description,
			HexColor:    project.HexColor,
		},
		Views:  []ProjectTemplateView{},
		Labels: []ProjectTemplateLabel{},
		Fields: defaultProjectTemplateFields(),
	}

	views := []*ProjectView{}
	if err := s.Where("project_id = ?", projectID).OrderBy("position ASC, id ASC").Find(&views); err != nil {
		return nil, err
	}
	viewIDs := make([]int64, 0, len(views))
	for _, view := range views {
		viewIDs = append(viewIDs, view.ID)
	}

	bucketsByView := make(map[int64][]*Bucket, len(views))
	if len(viewIDs) > 0 {
		buckets := []*Bucket{}
		if err := s.In("project_view_id", viewIDs).OrderBy("position ASC, id ASC").Find(&buckets); err != nil {
			return nil, err
		}
		for _, bucket := range buckets {
			bucketsByView[bucket.ProjectViewID] = append(bucketsByView[bucket.ProjectViewID], bucket)
		}
	}

	tasks := []*Task{}
	if err := s.Where("project_id = ?", projectID).Find(&tasks); err != nil {
		return nil, err
	}
	taskIDs := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		taskIDs = append(taskIDs, task.ID)
	}

	labelSpecs := make(map[int64]ProjectTemplateLabel)
	if len(taskIDs) > 0 {
		labels, _, _, err := GetLabelsByTaskIDs(s, taskIDs, nil, -1)
		if err != nil {
			return nil, err
		}
		for _, entry := range labels {
			if entry == nil || entry.ID == 0 {
				continue
			}
			if _, exists := labelSpecs[entry.ID]; exists {
				continue
			}
			labelSpecs[entry.ID] = ProjectTemplateLabel{
				Title:       entry.Title,
				Description: entry.Description,
				HexColor:    entry.HexColor,
			}
		}
	}
	labelIDs := make([]int64, 0, len(labelSpecs))
	for id := range labelSpecs {
		labelIDs = append(labelIDs, id)
	}
	sort.Slice(labelIDs, func(i, j int) bool { return labelIDs[i] < labelIDs[j] })
	for _, id := range labelIDs {
		snapshot.Labels = append(snapshot.Labels, labelSpecs[id])
	}

	for _, view := range views {
		viewKey := fmt.Sprintf("view-%d", view.ID)
		viewSnapshot := ProjectTemplateView{
			Key:                     viewKey,
			Title:                   view.Title,
			ViewKind:                view.ViewKind,
			Position:                view.Position,
			Filter:                  view.Filter,
			BucketConfigurationMode: view.BucketConfigurationMode,
			BucketConfiguration:     view.BucketConfiguration,
			Buckets:                 []ProjectTemplateBucket{},
		}
		bucketKeyByID := make(map[int64]string, len(bucketsByView[view.ID]))
		for _, bucket := range bucketsByView[view.ID] {
			key := fmt.Sprintf("bucket-%d", bucket.ID)
			bucketKeyByID[bucket.ID] = key
			viewSnapshot.Buckets = append(viewSnapshot.Buckets, ProjectTemplateBucket{
				Key:      key,
				Title:    bucket.Title,
				Limit:    bucket.Limit,
				Position: bucket.Position,
			})
		}
		if key, ok := bucketKeyByID[view.DefaultBucketID]; ok {
			viewSnapshot.DefaultBucketKey = key
		}
		if key, ok := bucketKeyByID[view.DoneBucketID]; ok {
			viewSnapshot.DoneBucketKey = key
		}
		snapshot.Views = append(snapshot.Views, viewSnapshot)
	}

	return snapshot, nil
}

// ProjectTemplateFromProject is the CRUDable request used to capture a project as a template.
type ProjectTemplateFromProject struct {
	// The source project id from the URL.
	ProjectID int64 `json:"-" param:"projectid"`
	// The template name. If omitted, the source project title plus " template" is used.
	Title string `json:"title" maxLength:"250" doc:"The name for the new project template."`
	// The template description.
	Description string `json:"description" doc:"An optional description for the template."`
	// The created template.
	Template *ProjectTemplate `json:"template,omitempty" readOnly:"true" doc:"The created project template."`

	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// CanCreate requires read access to the source project.
func (p *ProjectTemplateFromProject) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	source := &Project{ID: p.ProjectID}
	canRead, _, err := source.CanRead(s, a)
	return canRead, err
}

// Create captures the source project and stores a template owned by the caller.
func (p *ProjectTemplateFromProject) Create(s *xorm.Session, a web.Auth) error {
	source, err := GetProjectSimpleByID(s, p.ProjectID)
	if err != nil {
		return err
	}
	snapshot, err := BuildProjectTemplateSnapshot(s, p.ProjectID)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(p.Title)
	if name == "" {
		name = source.Title + " template"
	}
	template := &ProjectTemplate{
		Title:           name,
		Description:     p.Description,
		SourceProjectID: source.ID,
		Snapshot:        *snapshot,
	}
	if err := template.Create(s, a); err != nil {
		return err
	}
	p.Template = template
	return nil
}
