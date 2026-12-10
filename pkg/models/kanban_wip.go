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
	"time"

	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

// BucketUpdatedEvent is emitted after a bucket's configuration or WIP exemption changes.
type BucketUpdatedEvent struct {
	ProjectID int64      `json:"project_id"`
	ViewID    int64      `json:"view_id"`
	Bucket    *Bucket    `json:"bucket"`
	Doer      *user.User `json:"doer"`
}

// Name identifies the event on the internal event bus and WebSocket push.
func (e *BucketUpdatedEvent) Name() string {
	return "kanban.bucket.updated"
}

type bucketWIPCountRow struct {
	BucketID int64 `xorm:"bucket_id"`
	WIPCount int64 `xorm:"wip_count"`
}

// populateBucketsWIPState fills the effective in-progress count and active
// exemption IDs for every bucket in one view. Exempt unfinished tasks remain
// physically in the column but do not consume the WIP capacity.
func populateBucketsWIPState(s *xorm.Session, viewID int64, buckets []*Bucket) error {
	if len(buckets) == 0 {
		return nil
	}

	countRows := make([]bucketWIPCountRow, 0)
	err := s.
		Table("task_buckets").
		Join("INNER", "tasks", "tasks.id = task_buckets.task_id").
		Where("task_buckets.project_view_id = ?", viewID).
		And("tasks.done = ?", false).
		And("task_buckets.wip_exempt = ?", false).
		GroupBy("task_buckets.bucket_id").
		Select("task_buckets.bucket_id AS bucket_id, COUNT(*) AS wip_count").
		Find(&countRows)
	if err != nil {
		return err
	}

	counts := make(map[int64]int64, len(countRows))
	for _, row := range countRows {
		counts[row.BucketID] = row.WIPCount
	}

	exemptPlacements := []*TaskBucket{}
	err = s.
		Cols("task_id", "bucket_id").
		Where("project_view_id = ? AND wip_exempt = ?", viewID, true).
		Find(&exemptPlacements)
	if err != nil {
		return err
	}

	exemptTaskIDs := make(map[int64][]int64)
	for _, placement := range exemptPlacements {
		exemptTaskIDs[placement.BucketID] = append(exemptTaskIDs[placement.BucketID], placement.TaskID)
	}

	for _, bucket := range buckets {
		bucket.WIPCount = counts[bucket.ID]
		bucket.WIPExemptTaskIDs = exemptTaskIDs[bucket.ID]
	}

	return nil
}

func countEffectiveWIPTasks(s *xorm.Session, bucketID int64) (int64, error) {
	return s.
		Join("INNER", "tasks", "tasks.id = task_buckets.task_id").
		Where(
			"task_buckets.bucket_id = ? AND tasks.done = ? AND task_buckets.wip_exempt = ?",
			bucketID,
			false,
			false,
		).
		Count(&TaskBucket{})
}

// lockBucketRowForUpdate takes the same row lock as the position locks used by
// task moves. On MySQL and PostgreSQL it serializes capacity checks and updates
// for one column; SQLite's single writer already serializes transactions.
func lockBucketRowForUpdate(s *xorm.Session, bucketID int64) error {
	locked := &Bucket{ID: bucketID}
	exists, err := lockingSession(s).Where("id = ?", bucketID).Get(locked)
	if err != nil {
		return err
	}
	if !exists {
		return ErrBucketDoesNotExist{BucketID: bucketID}
	}
	return nil
}

func enforceBucketWIPLimitForMove(s *xorm.Session, task *Task, bucketID int64) error {
	if task == nil || task.Done {
		return nil
	}

	if err := lockBucketRowForUpdate(s, bucketID); err != nil {
		return err
	}

	wipCount, err := countEffectiveWIPTasks(s, bucketID)
	if err != nil {
		return err
	}

	bucket := &Bucket{}
	exists, err := s.Where("id = ?", bucketID).Get(bucket)
	if err != nil {
		return err
	}
	if !exists {
		return ErrBucketDoesNotExist{BucketID: bucketID}
	}

	if bucket.WIPLimit > 0 && wipCount >= bucket.WIPLimit {
		return ErrBucketWIPLimitExceeded{
			BucketID: bucketID,
			Limit:    bucket.WIPLimit,
			TaskID:   task.ID,
		}
	}

	return nil
}

func dispatchBucketUpdatedOnCommit(s *xorm.Session, a web.Auth, bucket *Bucket) {
	events.DispatchOnCommit(s, &BucketUpdatedEvent{
		ProjectID: bucket.ProjectID,
		ViewID:    bucket.ProjectViewID,
		Bucket:    bucket,
		Doer:      doerFromAuth(s, a),
	})
}

// SetBucketWIPExemption grants or revokes an administrator's temporary override
// for one task placement in a column. The exemption is scoped to the current
// task-bucket row and is cleared when the task moves to another column.
func SetBucketWIPExemption(
	s *xorm.Session,
	a web.Auth,
	projectID int64,
	viewID int64,
	bucketID int64,
	taskID int64,
	exempt bool,
) (*Bucket, error) {
	bucket, err := getBucketByID(s, bucketID)
	if err != nil {
		return nil, err
	}
	if bucket.ProjectViewID != viewID {
		return nil, ErrBucketDoesNotBelongToProjectView{
			BucketID:      bucketID,
			ProjectViewID: viewID,
		}
	}

	view, err := GetProjectViewByIDAndProject(s, viewID, projectID)
	if err != nil {
		return nil, err
	}

	isAdmin, err := (&Project{ID: view.ProjectID}).IsAdmin(s, a)
	if err != nil {
		return nil, err
	}
	if !isAdmin {
		return nil, ErrGenericForbidden{}
	}

	if _, err = lockProjectViewsForPositionUpdate(s, view.ProjectID); err != nil {
		return nil, err
	}
	if err = lockBucketRowForUpdate(s, bucketID); err != nil {
		return nil, err
	}

	placement := &TaskBucket{}
	exists, err := s.
		Where("task_id = ? AND project_view_id = ? AND bucket_id = ?", taskID, viewID, bucketID).
		Get(placement)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWIPExemptionTaskNotInBucket{BucketID: bucketID, TaskID: taskID}
	}

	values := map[string]any{
		"wip_exempt": exempt,
	}
	if exempt {
		values["wip_exempt_by_id"] = a.GetID()
		values["wip_exempted_at"] = time.Now()
	} else {
		values["wip_exempt_by_id"] = nil
		values["wip_exempted_at"] = nil
	}

	_, err = s.
		Table("task_buckets").
		Where("task_id = ? AND project_view_id = ? AND bucket_id = ?", taskID, viewID, bucketID).
		Update(values)
	if err != nil {
		return nil, err
	}

	updated, err := getBucketByID(s, bucketID)
	if err != nil {
		return nil, err
	}
	updated.ProjectID = projectID
	if err = populateBucketsWIPState(s, viewID, []*Bucket{updated}); err != nil {
		return nil, err
	}

	dispatchBucketUpdatedOnCommit(s, a, updated)
	return updated, nil
}
