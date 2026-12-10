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
	"code.vikunja.io/api/pkg/models"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID:          "20261210090107",
		Description: "Add project and task template tables",
		Migrate: func(tx *xorm.Engine) error {
			// Both tables are new, so a full Sync2 is safe and creates their indexes.
			return tx.Sync2(&models.ProjectTemplate{}, &models.TaskTemplate{}) //nolint:forbidigo // brand-new tables; Rollback drops both
		},
		Rollback: func(tx *xorm.Engine) error {
			return tx.DropTables(&models.TaskTemplate{}, &models.ProjectTemplate{})
		},
	})
}
