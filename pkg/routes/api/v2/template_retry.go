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
	"strings"
	"time"

	"code.vikunja.io/api/pkg/web"
	"code.vikunja.io/api/pkg/web/handler"
)

// doTemplateCreate retries only transient SQLite write-lock contention.
// PostgreSQL and MySQL provide row/transaction locking and do not hit this
// path; SQLite test/in-memory deployments can return a lock while two
// independent template instantiations write at the same instant.
func doTemplateCreateWithLockRetry(ctx context.Context, obj handler.CObject, a web.Auth) error {
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		err = handler.DoCreate(ctx, obj, a)
		if err == nil || !isTransientTemplateLockError(err) {
			return err
		}
		time.Sleep(time.Duration(10*(attempt+1)) * time.Millisecond)
	}
	return err
}

func isTransientTemplateLockError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "database is locked") || strings.Contains(message, "database table is locked")
}
