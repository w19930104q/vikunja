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
	"bufio"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

// TaskExportFormat is the serialization format of a task archive.
type TaskExportFormat string

const (
	TaskExportFormatCSV  TaskExportFormat = "csv"
	TaskExportFormatJSON TaskExportFormat = "json"
)

const (
	// taskExportBatchSize bounds the number of task rows and their hydrated
	// associations held at once. The cursor is the primary key, so each batch
	// uses an index range instead of a deep OFFSET.
	taskExportBatchSize = 1000
	taskExportWriteSize = 256 * 1024
)

// ParseTaskExportFormat validates the requested export format. An empty value
// resolves to CSV, the format that is easiest for spreadsheet software to open.
func ParseTaskExportFormat(value string) (TaskExportFormat, error) {
	switch TaskExportFormat(strings.ToLower(strings.TrimSpace(value))) {
	case "", TaskExportFormatCSV:
		return TaskExportFormatCSV, nil
	case TaskExportFormatJSON:
		return TaskExportFormatJSON, nil
	default:
		return "", InvalidFieldErrorWithMessage([]string{"format"}, "format must be csv or json")
	}
}

// ParseTaskExportTime parses RFC 3339, common date-time layouts and date-only
// values. An empty string returns nil. When endOfDay is true, a date-only
// value means the whole UTC day through 23:59:59.
func ParseTaskExportTime(value string, endOfDay bool) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	if day, err := time.Parse("2006-01-02", value); err == nil {
		if endOfDay {
			day = day.Add(24*time.Hour - time.Second)
		}
		day = day.UTC()
		return &day, nil
	}

	parsed, err := parseTimeFromUserInput(value, time.UTC)
	if err != nil {
		return nil, InvalidFieldErrorWithMessage([]string{"time range"}, fmt.Sprintf("invalid timestamp %q: %v", value, err))
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

// TaskExportFilter selects the stable snapshot used by an export.
type TaskExportFilter struct {
	ProjectIDs  []int64
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	DueFrom     *time.Time
	DueTo       *time.Time
}

func (f TaskExportFilter) normalizedProjectIDs() []int64 {
	seen := make(map[int64]struct{}, len(f.ProjectIDs))
	ids := make([]int64, 0, len(f.ProjectIDs))
	for _, id := range f.ProjectIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

// Validate checks the explicit time ranges are ordered.
func (f TaskExportFilter) Validate() error {
	if f.CreatedFrom != nil && f.CreatedTo != nil && f.CreatedFrom.After(*f.CreatedTo) {
		return InvalidFieldErrorWithMessage([]string{"created_from", "created_to"}, "created_from must not be after created_to")
	}
	if f.DueFrom != nil && f.DueTo != nil && f.DueFrom.After(*f.DueTo) {
		return InvalidFieldErrorWithMessage([]string{"due_from", "due_to"}, "due_from must not be after due_to")
	}
	return nil
}

// TaskExportProject is the project/list metadata included in a JSON archive
// and denormalized onto every CSV row.
type TaskExportProject struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Identifier  string    `json:"identifier"`
	Description string    `json:"description"`
	OwnerID     int64     `json:"owner_id"`
	IsArchived  bool      `json:"is_archived"`
	Created     time.Time `json:"created"`
	Updated     time.Time `json:"updated"`
}

// TaskExportLabel is the compact label representation in an export row.
type TaskExportLabel struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// TaskExportBucket identifies a kanban column/list association. A task can be
// in different buckets in different project views.
type TaskExportBucket struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	ProjectViewID int64  `json:"project_view_id"`
}

// TaskExportRecord is one exported task. CSV flattening uses csvRow.
type TaskExportRecord struct {
	TaskID            int64              `json:"task_id"`
	ProjectID         int64              `json:"project_id"`
	ProjectTitle      string             `json:"project_title"`
	ProjectIdentifier string             `json:"project_identifier"`
	Buckets           []TaskExportBucket `json:"buckets"`
	BucketNames       []string           `json:"bucket_names"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Labels            []TaskExportLabel  `json:"labels"`
	DueDate           *time.Time         `json:"due_date,omitempty"`
	PercentDone       float64            `json:"percent_done"`
	Done              bool               `json:"done"`
	CreatedByID       int64              `json:"created_by_id"`
	CreatedByUsername string             `json:"created_by_username"`
	CreatedByName     string             `json:"created_by_name"`
	CreatedAt         time.Time          `json:"created_at"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

var taskExportCSVHeader = []string{
	"task_id",
	"project_id",
	"project_name",
	"project_identifier",
	"bucket_ids",
	"bucket_names",
	"task_title",
	"description",
	"label_ids",
	"labels",
	"due_date_utc",
	"percent_done",
	"done",
	"created_by_id",
	"created_by_username",
	"created_by_name",
	"created_at_utc",
	"updated_at_utc",
}

func (r TaskExportRecord) csvRow() []string {
	bucketIDs := make([]string, 0, len(r.Buckets))
	bucketNames := make([]string, 0, len(r.BucketNames))
	for _, bucket := range r.Buckets {
		bucketIDs = append(bucketIDs, strconv.FormatInt(bucket.ID, 10))
	}
	bucketNames = append(bucketNames, r.BucketNames...)

	labelIDs := make([]string, 0, len(r.Labels))
	labelNames := make([]string, 0, len(r.Labels))
	for _, label := range r.Labels {
		labelIDs = append(labelIDs, strconv.FormatInt(label.ID, 10))
		labelNames = append(labelNames, label.Title)
	}

	return []string{
		strconv.FormatInt(r.TaskID, 10),
		strconv.FormatInt(r.ProjectID, 10),
		r.ProjectTitle,
		r.ProjectIdentifier,
		strings.Join(bucketIDs, "; "),
		strings.Join(bucketNames, "; "),
		r.Title,
		r.Description,
		strings.Join(labelIDs, "; "),
		strings.Join(labelNames, "; "),
		formatExportCSVTime(r.DueDate),
		strconv.FormatFloat(r.PercentDone, 'f', -1, 64),
		strconv.FormatBool(r.Done),
		strconv.FormatInt(r.CreatedByID, 10),
		r.CreatedByUsername,
		r.CreatedByName,
		formatExportCSVTime(&r.CreatedAt),
		formatExportCSVTime(&r.UpdatedAt),
	}
}

func formatExportCSVTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02 15:04:05")
}

type taskExportFilterJSON struct {
	ProjectIDs  []int64    `json:"project_ids"`
	CreatedFrom *time.Time `json:"created_from,omitempty"`
	CreatedTo   *time.Time `json:"created_to,omitempty"`
	DueFrom     *time.Time `json:"due_from,omitempty"`
	DueTo       *time.Time `json:"due_to,omitempty"`
}

// TaskExportStream reads one repeatable-read snapshot and writes a CSV or JSON
// archive without accumulating all tasks in memory.
type TaskExportStream struct {
	s      *xorm.Session
	auth   web.Auth
	filter TaskExportFilter

	projects   []*Project
	projectMap map[int64]*Project
	projectIDs []int64

	batchSize int

	// DescriptionConverter optionally transforms stored HTML descriptions
	// (for example to Markdown) immediately before a row is serialized.
	DescriptionConverter func(string) string
}

// NewTaskExportStream starts the snapshot transaction and resolves the
// authorized project scope. The caller must call Close after streaming.
func NewTaskExportStream(ctx context.Context, auth web.Auth, filter TaskExportFilter) (*TaskExportStream, error) {
	if auth == nil {
		return nil, ErrGenericForbidden{}
	}
	if err := filter.Validate(); err != nil {
		return nil, err
	}

	s := db.NewAutocommitSession()
	db.SetSessionContext(ctx, s)
	// Repeatable read gives every batch and association query the same database
	// snapshot. SQLite ignores the requested level and its deferred transaction
	// still establishes one read snapshot on the first SELECT.
	if err := s.BeginTx(&sql.TxOptions{Isolation: sql.LevelRepeatableRead}); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("begin task export snapshot: %w", err)
	}

	e := &TaskExportStream{
		s:          s,
		auth:       auth,
		filter:     filter,
		projectMap: make(map[int64]*Project),
		batchSize:  taskExportBatchSize,
	}
	if err := e.loadProjects(); err != nil {
		_ = e.Close()
		return nil, err
	}
	return e, nil
}

// Close rolls back the read-only snapshot and returns its connection.
func (e *TaskExportStream) Close() error {
	if e == nil || e.s == nil {
		return nil
	}
	_ = e.s.Rollback()
	return e.s.Close()
}

func (e *TaskExportStream) loadProjects() error {
	requestedIDs := e.filter.normalizedProjectIDs()

	if len(requestedIDs) > 0 {
		e.projects = make([]*Project, 0, len(requestedIDs))
		for _, id := range requestedIDs {
			project := &Project{ID: id}
			canRead, _, err := project.CanRead(e.s, e.auth)
			if err != nil {
				return err
			}
			if !canRead {
				return ErrUserDoesNotHaveAccessToProject{ProjectID: id, UserID: e.auth.GetID()}
			}
			e.projects = append(e.projects, project)
		}
	} else {
		accessCond, err := accessibleProjectIDsCond(e.s, e.auth, "projects.id")
		if err != nil {
			return err
		}
		var projects []*Project
		if err := e.s.Where(accessCond).OrderBy("projects.id ASC").Find(&projects); err != nil {
			return fmt.Errorf("load export projects: %w", err)
		}
		e.projects = projects
	}

	e.projectIDs = make([]int64, 0, len(e.projects))
	for _, project := range e.projects {
		e.projectMap[project.ID] = project
		e.projectIDs = append(e.projectIDs, project.ID)
	}
	return nil
}

// WriteTo writes the complete archive and returns the number of task rows.
func (e *TaskExportStream) WriteTo(w io.Writer, format TaskExportFormat) (int, error) {
	format, err := ParseTaskExportFormat(string(format))
	if err != nil {
		return 0, err
	}
	buffered := bufio.NewWriterSize(w, taskExportWriteSize)

	var count int
	switch format {
	case TaskExportFormatCSV:
		count, err = e.writeCSV(buffered)
	case TaskExportFormatJSON:
		count, err = e.writeJSON(buffered)
	default:
		err = fmt.Errorf("unsupported task export format %q", format)
	}
	if err != nil {
		return count, err
	}
	if err := buffered.Flush(); err != nil {
		return count, fmt.Errorf("flush task export: %w", err)
	}
	return count, nil
}

func (e *TaskExportStream) writeCSV(w *bufio.Writer) (int, error) {
	// UTF-8 BOM keeps Excel and WPS from guessing the encoding for Chinese text.
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return 0, err
	}
	csvWriter := csv.NewWriter(w)
	csvWriter.UseCRLF = true
	if err := csvWriter.Write(taskExportCSVHeader); err != nil {
		return 0, err
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return 0, err
	}

	count, err := e.writeTaskBatches(func(records []TaskExportRecord) error {
		for _, record := range records {
			if e.DescriptionConverter != nil {
				record.Description = e.DescriptionConverter(record.Description)
			}
			if err := csvWriter.Write(record.csvRow()); err != nil {
				return err
			}
		}
		csvWriter.Flush()
		if err := csvWriter.Error(); err != nil {
			return err
		}
		return w.Flush()
	})
	if err != nil {
		return count, err
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return count, err
	}
	return count, nil
}

func (e *TaskExportStream) writeJSON(w *bufio.Writer) (int, error) {
	generatedAt := time.Now().UTC()
	filterJSON := taskExportFilterJSON{
		ProjectIDs:  e.filter.normalizedProjectIDs(),
		CreatedFrom: e.filter.CreatedFrom,
		CreatedTo:   e.filter.CreatedTo,
		DueFrom:     e.filter.DueFrom,
		DueTo:       e.filter.DueTo,
	}

	if _, err := w.WriteString(`{"schema_version":1,"format":"vikunja-task-export","generated_at":`); err != nil {
		return 0, err
	}
	if err := writeJSONValue(w, generatedAt); err != nil {
		return 0, err
	}
	if _, err := w.WriteString(`,"filters":`); err != nil {
		return 0, err
	}
	if err := writeJSONValue(w, filterJSON); err != nil {
		return 0, err
	}
	if _, err := w.WriteString(`,"projects":[`); err != nil {
		return 0, err
	}
	for i, project := range e.projects {
		if i > 0 {
			if err := w.WriteByte(','); err != nil {
				return 0, err
			}
		}
		dto := e.projectDTO(project)
		if err := writeJSONValue(w, dto); err != nil {
			return 0, err
		}
	}
	if _, err := w.WriteString(`],"tasks":[`); err != nil {
		return 0, err
	}

	first := true
	count, err := e.writeTaskBatches(func(records []TaskExportRecord) error {
		for _, record := range records {
			if e.DescriptionConverter != nil {
				record.Description = e.DescriptionConverter(record.Description)
			}
			if !first {
				if err := w.WriteByte(','); err != nil {
					return err
				}
			}
			first = false
			if err := writeJSONValue(w, record); err != nil {
				return err
			}
		}
		return w.Flush()
	})
	if err != nil {
		return count, err
	}
	if _, err := w.WriteString(`]}`); err != nil {
		return count, err
	}
	return count, nil
}

func (e *TaskExportStream) projectDTO(project *Project) TaskExportProject {
	description := project.Description
	if e.DescriptionConverter != nil {
		description = e.DescriptionConverter(description)
	}
	return TaskExportProject{
		ID:          project.ID,
		Title:       project.Title,
		Identifier:  project.Identifier,
		Description: description,
		OwnerID:     project.OwnerID,
		IsArchived:  project.IsArchived,
		Created:     project.Created.UTC(),
		Updated:     project.Updated.UTC(),
	}
}

// writeTaskBatches walks tasks by primary-key cursor and hands hydrated records
// to writeBatch. Only one batch of records and association maps is live.
func (e *TaskExportStream) writeTaskBatches(writeBatch func([]TaskExportRecord) error) (int, error) {
	if len(e.projectIDs) == 0 {
		return 0, nil
	}

	count := 0
	var lastID int64
	for {
		tasks, err := e.fetchTaskBatch(lastID)
		if err != nil {
			return count, err
		}
		if len(tasks) == 0 {
			return count, nil
		}

		records, err := e.buildRecords(tasks)
		if err != nil {
			return count, err
		}
		if err := writeBatch(records); err != nil {
			return count, err
		}

		count += len(records)
		lastID = tasks[len(tasks)-1].ID
		if len(tasks) < e.batchSize {
			return count, nil
		}
	}
}

func (e *TaskExportStream) fetchTaskBatch(lastID int64) ([]*Task, error) {
	cond := builder.And(
		builder.In("tasks.project_id", e.projectIDs),
		builder.Gt{"tasks.id": lastID},
		taskNotDeletedCond("tasks"),
	)
	if e.filter.CreatedFrom != nil {
		cond = cond.And(builder.Gte{"tasks.created": *e.filter.CreatedFrom})
	}
	if e.filter.CreatedTo != nil {
		cond = cond.And(builder.Lte{"tasks.created": *e.filter.CreatedTo})
	}
	if e.filter.DueFrom != nil {
		cond = cond.And(builder.Gte{"tasks.due_date": *e.filter.DueFrom})
	}
	if e.filter.DueTo != nil {
		cond = cond.And(builder.Lte{"tasks.due_date": *e.filter.DueTo})
	}

	var tasks []*Task
	err := e.s.
		Where(cond).
		OrderBy("tasks.id ASC").
		Limit(e.batchSize).
		Find(&tasks)
	if err != nil {
		return nil, fmt.Errorf("fetch task export batch after id %d: %w", lastID, err)
	}
	return tasks, nil
}

func (e *TaskExportStream) buildRecords(tasks []*Task) ([]TaskExportRecord, error) {
	taskIDs := make([]int64, 0, len(tasks))
	creatorIDs := make([]int64, 0, len(tasks))
	for _, task := range tasks {
		taskIDs = append(taskIDs, task.ID)
		if task.CreatedByID != 0 {
			creatorIDs = append(creatorIDs, task.CreatedByID)
		}
	}

	labelsByTask, err := e.loadLabels(taskIDs)
	if err != nil {
		return nil, err
	}
	creators, err := e.loadCreators(creatorIDs)
	if err != nil {
		return nil, err
	}
	bucketsByTask, err := e.loadBuckets(taskIDs)
	if err != nil {
		return nil, err
	}

	records := make([]TaskExportRecord, 0, len(tasks))
	for _, task := range tasks {
		record := TaskExportRecord{
			TaskID:      task.ID,
			ProjectID:   task.ProjectID,
			Title:       task.Title,
			Description: task.Description,
			PercentDone: task.PercentDone,
			Done:        task.Done,
			CreatedByID: task.CreatedByID,
			CreatedAt:   task.Created.UTC(),
			UpdatedAt:   task.Updated.UTC(),
			Labels:      labelsByTask[task.ID],
			Buckets:     bucketsByTask[task.ID],
			BucketNames: make([]string, 0, len(bucketsByTask[task.ID])),
		}
		if record.Labels == nil {
			record.Labels = []TaskExportLabel{}
		}
		if record.Buckets == nil {
			record.Buckets = []TaskExportBucket{}
		}
		for _, bucket := range record.Buckets {
			record.BucketNames = append(record.BucketNames, bucket.Title)
		}
		if project := e.projectMap[task.ProjectID]; project != nil {
			record.ProjectTitle = project.Title
			record.ProjectIdentifier = project.Identifier
		}
		if creator, ok := creators[task.CreatedByID]; ok && creator != nil {
			record.CreatedByUsername = creator.Username
			record.CreatedByName = creator.Name
		}
		if !task.DueDate.IsZero() {
			dueDate := task.DueDate.UTC()
			record.DueDate = &dueDate
		}
		records = append(records, record)
	}
	return records, nil
}

func (e *TaskExportStream) loadLabels(taskIDs []int64) (map[int64][]TaskExportLabel, error) {
	result := make(map[int64][]TaskExportLabel)
	if len(taskIDs) == 0 {
		return result, nil
	}
	rows, _, _, err := GetLabelsByTaskIDs(e.s, taskIDs, nil, -1)
	if err != nil {
		return nil, fmt.Errorf("load export labels: %w", err)
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		result[row.TaskID] = append(result[row.TaskID], TaskExportLabel{
			ID:    row.ID,
			Title: row.Title,
		})
	}
	return result, nil
}

func (e *TaskExportStream) loadCreators(creatorIDs []int64) (map[int64]*user.User, error) {
	result := make(map[int64]*user.User)
	if len(creatorIDs) == 0 {
		return result, nil
	}
	uniqueIDs := make([]int64, 0, len(creatorIDs))
	seen := make(map[int64]struct{}, len(creatorIDs))
	for _, id := range creatorIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}

	users := []*user.User{}
	if err := e.s.
		Table("users").
		Select("id, name, username").
		In("id", uniqueIDs).
		Find(&users); err != nil {
		return nil, fmt.Errorf("load export creators: %w", err)
	}
	for _, u := range users {
		result[u.ID] = u
	}
	return result, nil
}

type taskExportBucketRow struct {
	TaskID        int64  `xorm:"task_id"`
	BucketID      int64  `xorm:"bucket_id"`
	ProjectViewID int64  `xorm:"project_view_id"`
	Title         string `xorm:"title"`
}

func (e *TaskExportStream) loadBuckets(taskIDs []int64) (map[int64][]TaskExportBucket, error) {
	result := make(map[int64][]TaskExportBucket)
	if len(taskIDs) == 0 {
		return result, nil
	}
	rows := []taskExportBucketRow{}
	err := e.s.
		Table("task_buckets").
		Select("task_buckets.task_id AS task_id, task_buckets.bucket_id AS bucket_id, task_buckets.project_view_id AS project_view_id, buckets.title AS title").
		Join("INNER", "buckets", "buckets.id = task_buckets.bucket_id").
		In("task_buckets.task_id", taskIDs).
		OrderBy("task_buckets.project_view_id ASC, task_buckets.bucket_id ASC").
		Find(&rows)
	if err != nil {
		return nil, fmt.Errorf("load export buckets: %w", err)
	}
	for _, row := range rows {
		result[row.TaskID] = append(result[row.TaskID], TaskExportBucket{
			ID:            row.BucketID,
			Title:         row.Title,
			ProjectViewID: row.ProjectViewID,
		})
	}
	return result, nil
}

func writeJSONValue(w *bufio.Writer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}
