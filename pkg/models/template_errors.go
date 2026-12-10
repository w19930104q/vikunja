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
	"errors"
	"fmt"
	"net/http"

	"code.vikunja.io/api/pkg/web"
)

const (
	// ErrCodeProjectTemplateDoesNotExist is the domain code for a missing project template.
	ErrCodeProjectTemplateDoesNotExist = 20101
	// ErrCodeTaskTemplateDoesNotExist is the domain code for a missing task template.
	ErrCodeTaskTemplateDoesNotExist = 20102
	// ErrCodeTemplateSnapshotInvalid is the domain code for an unusable template snapshot.
	ErrCodeTemplateSnapshotInvalid = 20103
)

// ErrProjectTemplateDoesNotExist represents a missing project template.
type ErrProjectTemplateDoesNotExist struct {
	TemplateID int64
}

// IsErrProjectTemplateDoesNotExist reports whether err is this error.
func IsErrProjectTemplateDoesNotExist(err error) bool {
	var errProjectTemplateDoesNotExist ErrProjectTemplateDoesNotExist
	ok := errors.As(err, &errProjectTemplateDoesNotExist)
	return ok
}

func (err ErrProjectTemplateDoesNotExist) Error() string {
	return fmt.Sprintf("Project template does not exist [TemplateID: %d]", err.TemplateID)
}

// HTTPError implements web.HTTPErrorProcessor.
func (err ErrProjectTemplateDoesNotExist) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusNotFound,
		Code:     ErrCodeProjectTemplateDoesNotExist,
		Message:  "This project template does not exist.",
	}
}

// ErrTaskTemplateDoesNotExist represents a missing task template.
type ErrTaskTemplateDoesNotExist struct {
	TemplateID int64
}

// IsErrTaskTemplateDoesNotExist reports whether err is this error.
func IsErrTaskTemplateDoesNotExist(err error) bool {
	var errTaskTemplateDoesNotExist ErrTaskTemplateDoesNotExist
	ok := errors.As(err, &errTaskTemplateDoesNotExist)
	return ok
}

func (err ErrTaskTemplateDoesNotExist) Error() string {
	return fmt.Sprintf("Task template does not exist [TemplateID: %d]", err.TemplateID)
}

// HTTPError implements web.HTTPErrorProcessor.
func (err ErrTaskTemplateDoesNotExist) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusNotFound,
		Code:     ErrCodeTaskTemplateDoesNotExist,
		Message:  "This task template does not exist.",
	}
}

// ErrTemplateSnapshotInvalid represents a template snapshot that cannot be instantiated.
type ErrTemplateSnapshotInvalid struct {
	Reason string
}

// IsErrTemplateSnapshotInvalid reports whether err is this error.
func IsErrTemplateSnapshotInvalid(err error) bool {
	var errTemplateSnapshotInvalid ErrTemplateSnapshotInvalid
	ok := errors.As(err, &errTemplateSnapshotInvalid)
	return ok
}

func (err ErrTemplateSnapshotInvalid) Error() string {
	return fmt.Sprintf("Invalid template snapshot: %s", err.Reason)
}

// HTTPError implements web.HTTPErrorProcessor.
func (err ErrTemplateSnapshotInvalid) HTTPError() web.HTTPError {
	return web.HTTPError{
		HTTPCode: http.StatusBadRequest,
		Code:     ErrCodeTemplateSnapshotInvalid,
		Message:  "The template snapshot is invalid.",
	}
}
