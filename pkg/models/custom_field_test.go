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
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomFieldFilterReferenceParsing(t *testing.T) {
	filters, err := getTaskFiltersFromFilterString("custom_field_42 = 'High'", "UTC")
	require.NoError(t, err)
	require.Len(t, filters, 1)
	assert.Equal(t, int64(42), filters[0].customFieldID)
	assert.Equal(t, taskFilterComparatorEquals, filters[0].comparator)

	param := &sortParam{sortBy: "custom_field_7", orderBy: orderAscending}
	require.NoError(t, param.validate())
	assert.Equal(t, int64(7), param.customFieldID)
}

func TestCustomFieldSelectRenamePreservesValues(t *testing.T) {
	s := db.NewSession()
	defer s.Close()
	auth := &user.User{ID: 1}

	baseIndex := int64(9_100_000)
	field := &CustomField{
		ProjectID: 1,
		Title:     fmt.Sprintf("CF rename test %d", time.Now().UnixNano()),
		FieldType: CustomFieldTypeSelect,
		Options: []*CustomFieldOption{
			{Title: "Gold"},
			{Title: "Silver"},
		},
	}
	require.NoError(t, field.Create(s, auth))

	t.Cleanup(func() {
		cleanup := db.NewSession()
		defer cleanup.Close()
		_, _ = cleanup.Where("field_id = ?", field.ID).Delete(&TaskCustomFieldValue{})
		_, _ = cleanup.Where("field_id = ?", field.ID).Delete(&CustomFieldOption{})
		_, _ = cleanup.ID(field.ID).Delete(&CustomField{})
		_, _ = cleanup.Where("project_id = 1 AND `index` >= ? AND `index` < ?", baseIndex, baseIndex+10).Delete(&Task{})
		_ = cleanup.Commit()
	})

	gold := field.Options[0]
	task := &Task{
		Title:       "Custom field rename task",
		ProjectID:   1,
		Index:       baseIndex,
		CreatedByID: 1,
	}
	_, err := s.Insert(task)
	require.NoError(t, err)

	set, err := SetTaskCustomFieldValues(s, auth, task.ID, []*TaskCustomFieldValueInput{{
		FieldID:  field.ID,
		OptionID: &gold.ID,
	}})
	require.NoError(t, err)
	require.Len(t, set.Values, 1)
	assert.Equal(t, "Gold", set.Values[0].DisplayValue)

	field.Options[0].Title = "Gold Plus"
	require.NoError(t, field.Update(s, auth))

	valuesByTask, err := GetCustomFieldValuesForTasks(s, []int64{task.ID})
	require.NoError(t, err)
	values := valuesByTask[task.ID]
	require.Len(t, values, 1)
	assert.Equal(t, "Gold Plus", values[0].DisplayValue)
	require.NotNil(t, values[0].Option)
	assert.Equal(t, gold.ID, values[0].Option.ID)

	usage, err := CountCustomFieldUsage(s, field.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), usage.TaskCount)
	assert.Equal(t, int64(1), usage.ValueCount)

	require.NoError(t, field.Delete(s, auth))
	require.NoError(t, s.Commit())
}

func TestCustomFieldFilterAndSort1000Tasks(t *testing.T) {
	require.NoError(t, db.LoadFixtures())
	s := db.NewSession()
	defer s.Close()
	auth := &user.User{ID: 1}

	const taskCount = 1000
	baseIndex := int64(9_200_000)
	field := &CustomField{
		ProjectID: 1,
		Title:     fmt.Sprintf("CF performance test %d", time.Now().UnixNano()),
		FieldType: CustomFieldTypeSelect,
		Options: []*CustomFieldOption{
			{Title: "P0"},
			{Title: "P1"},
		},
	}
	require.NoError(t, field.Create(s, auth))
	p0 := field.Options[0]
	p1 := field.Options[1]

	t.Cleanup(func() {
		cleanup := db.NewSession()
		defer cleanup.Close()
		_, _ = cleanup.Where("field_id = ?", field.ID).Delete(&TaskCustomFieldValue{})
		_, _ = cleanup.Where("field_id = ?", field.ID).Delete(&CustomFieldOption{})
		_, _ = cleanup.ID(field.ID).Delete(&CustomField{})
		_, _ = cleanup.Where("project_id = 1 AND `index` >= ? AND `index` < ?", baseIndex, baseIndex+taskCount).Delete(&Task{})
		_ = cleanup.Commit()
	})

	tasks := make([]*Task, 0, taskCount)
	values := make([]*TaskCustomFieldValue, 0, taskCount)
	for i := 0; i < taskCount; i++ {
		task := &Task{
			Title:       fmt.Sprintf("Custom field performance task %04d", i),
			ProjectID:   1,
			Index:       baseIndex + int64(i),
			CreatedByID: 1,
		}
		_, err := s.Insert(task)
		require.NoError(t, err)
		tasks = append(tasks, task)

		option := p1.ID
		label := "P1"
		if i%3 == 0 {
			option = p0.ID
			label = "P0"
		}
		text := label
		values = append(values, &TaskCustomFieldValue{
			TaskID:    task.ID,
			FieldID:   field.ID,
			ProjectID: 1,
			OptionID:  option,
			TextValue: &text,
		})
	}
	for start := 0; start < len(values); start += 200 {
		end := min(start+200, len(values))
		_, err := s.Insert(values[start:end])
		require.NoError(t, err)
	}
	require.NoError(t, s.Commit())

	querySession := db.NewReadSession()
	defer querySession.Close()

	filterCollection := &TaskCollection{
		ProjectID: 1,
		Filter:    fmt.Sprintf("custom_field_%d = %d", field.ID, p0.ID),
	}
	start := time.Now()
	result, _, total, err := filterCollection.ReadAll(querySession, auth, "", 1, 100)
	elapsed := time.Since(start)
	require.NoError(t, err)
	filtered, ok := result.([]*Task)
	require.True(t, ok)
	assert.Equal(t, int64((taskCount+2)/3), total) // indices 0,3,...,999
	assert.Len(t, filtered, 100)
	assert.Less(t, elapsed, time.Second, "custom field filter with 1000 tasks took %s", elapsed)

	sortCollection := &TaskCollection{
		ProjectID: 1,
		SortBy:    []string{fmt.Sprintf("custom_field_%d", field.ID)},
		OrderBy:   []string{"asc"},
	}
	sortedResult, _, _, err := sortCollection.ReadAll(querySession, auth, "", 1, 100)
	require.NoError(t, err)
	sorted, ok := sortedResult.([]*Task)
	require.True(t, ok)
	require.Len(t, sorted, 100)
	firstValue := sorted[0].CustomFields
	require.NotEmpty(t, firstValue)
	assert.Equal(t, p0.ID, firstValue[0].OptionID)
}
