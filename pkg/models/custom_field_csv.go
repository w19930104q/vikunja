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
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/user"
)

// BuildProjectCustomFieldsCSV renders the standard task columns plus one column
// per project custom field. Tasks should already have CustomFields loaded.
func BuildProjectCustomFieldsCSV(fields []*CustomField, tasks []*Task) ([]byte, error) {
	var buffer bytes.Buffer
	// UTF-8 BOM lets spreadsheet software detect the encoding.
	buffer.Write([]byte{0xEF, 0xBB, 0xBF})
	writer := csv.NewWriter(&buffer)

	header := []string{
		"id",
		"identifier",
		"title",
		"done",
		"due_date",
		"priority",
		"assignees",
		"labels",
		"created",
		"updated",
	}
	for _, field := range fields {
		header = append(header, field.Title)
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, task := range tasks {
		row := []string{
			strconv.FormatInt(task.ID, 10),
			task.GetFullIdentifier(),
			task.Title,
			strconv.FormatBool(task.Done),
			formatCSVTime(task.DueDate),
			strconv.FormatInt(task.Priority, 10),
			formatAssigneesCSV(task.Assignees),
			formatLabelsCSV(task.Labels),
			formatCSVTime(task.Created),
			formatCSVTime(task.Updated),
		}
		valuesByField := make(map[int64]*TaskCustomFieldValue, len(task.CustomFields))
		for _, value := range task.CustomFields {
			if value != nil {
				valuesByField[value.FieldID] = value
			}
		}
		for _, field := range fields {
			value := valuesByField[field.ID]
			if value == nil {
				row = append(row, "")
				continue
			}
			if value.DisplayValue == "" {
				value.DisplayValue = CustomFieldValueDisplay(value)
			}
			row = append(row, value.DisplayValue)
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, fmt.Errorf("write custom field CSV: %w", err)
	}
	return buffer.Bytes(), nil
}

func formatCSVTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func formatAssigneesCSV(assignees []*user.User) string {
	names := make([]string, 0, len(assignees))
	for _, assignee := range assignees {
		if assignee != nil {
			names = append(names, assignee.Username)
		}
	}
	return strings.Join(names, ", ")
}

func formatLabelsCSV(labels []*Label) string {
	titles := make([]string, 0, len(labels))
	for _, label := range labels {
		if label != nil {
			titles = append(titles, label.Title)
		}
	}
	return strings.Join(titles, ", ")
}
