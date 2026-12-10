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

package migration

import (
	"time"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

type bucketsWIPLimit20261210120000 struct {
	WIPLimit int64 `xorm:"bigint not null default 0"`
}

func (bucketsWIPLimit20261210120000) TableName() string {
	return "buckets"
}

type taskBucketsWIPExemption20261210120000 struct {
	WIPExempt     bool       `xorm:"not null default false"`
	WIPExemptByID int64      `xorm:"bigint null"`
	WIPExemptedAt *time.Time `xorm:"datetime null"`
}

func (taskBucketsWIPExemption20261210120000) TableName() string {
	return "task_buckets"
}

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261210120000",
		Description: "Add kanban WIP limits and per-task exemption state",
		Migrate: func(tx *xorm.Engine) error {
			if err := partialSync(tx, bucketsWIPLimit20261210120000{}); err != nil {
				return err
			}
			return partialSync(tx, taskBucketsWIPExemption20261210120000{})
		},
		Rollback: func(tx *xorm.Engine) error {
			return nil
		},
	})
}
