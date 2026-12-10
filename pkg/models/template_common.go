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
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/xorm"
)

func addProjectTemplateCreators(s *xorm.Session, templates []*ProjectTemplate) error {
	userIDs := make([]int64, 0, len(templates))
	seen := make(map[int64]struct{}, len(templates))
	for _, template := range templates {
		if template == nil || template.OwnerID == 0 {
			continue
		}
		if _, ok := seen[template.OwnerID]; ok {
			continue
		}
		seen[template.OwnerID] = struct{}{}
		userIDs = append(userIDs, template.OwnerID)
	}
	if len(userIDs) == 0 {
		return nil
	}
	users, err := user.GetUsersByIDs(s, userIDs)
	if err != nil {
		return err
	}
	for _, template := range templates {
		if template != nil {
			template.CreatedBy = users[template.OwnerID]
		}
	}
	return nil
}

func addTaskTemplateCreators(s *xorm.Session, templates []*TaskTemplate) error {
	userIDs := make([]int64, 0, len(templates))
	seen := make(map[int64]struct{}, len(templates))
	for _, template := range templates {
		if template == nil || template.OwnerID == 0 {
			continue
		}
		if _, ok := seen[template.OwnerID]; ok {
			continue
		}
		seen[template.OwnerID] = struct{}{}
		userIDs = append(userIDs, template.OwnerID)
	}
	if len(userIDs) == 0 {
		return nil
	}
	users, err := user.GetUsersByIDs(s, userIDs)
	if err != nil {
		return err
	}
	for _, template := range templates {
		if template != nil {
			template.CreatedBy = users[template.OwnerID]
		}
	}
	return nil
}

// templateOwnerCanManage reports whether the caller owns a template or is an
// instance administrator. Template libraries are readable and reusable by every
// authenticated user so two users can instantiate the same template; only the
// owner and instance admins may change or remove the stored template.
func templateOwnerCanManage(s *xorm.Session, ownerID int64, a web.Auth) bool {
	if a.GetID() == ownerID {
		return true
	}
	return isInstanceAdmin(s, a)
}
