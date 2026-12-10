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
	"strconv"
	"strings"
	"time"

	"code.vikunja.io/api/pkg/db"

	"xorm.io/builder"
	"xorm.io/xorm"
	"xorm.io/xorm/schemas"
)

func walkCustomFieldFilters(filters []*taskFilter, visit func(*taskFilter)) {
	for _, filter := range filters {
		if filter == nil {
			continue
		}
		if nested, ok := filter.value.([]*taskFilter); ok {
			walkCustomFieldFilters(nested, visit)
			continue
		}
		visit(filter)
	}
}

// prepareCustomFieldMetadata resolves field types for parsed custom filters and
// custom sort references. A missing field keeps the text column; its value rows
// were deleted with the field, so the resulting predicate matches nothing.
func prepareCustomFieldMetadata(s *xorm.Session, opts *taskSearchOptions) error {
	if opts == nil {
		return nil
	}

	ids := make(map[int64]struct{})
	walkCustomFieldFilters(opts.parsedFilters, func(f *taskFilter) {
		if f.customFieldID != 0 {
			ids[f.customFieldID] = struct{}{}
		}
	})
	for _, param := range opts.sortby {
		if param != nil && param.customFieldID != 0 {
			ids[param.customFieldID] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}

	idList := make([]int64, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	fields := []*CustomField{}
	if err := s.In("id", idList).Find(&fields); err != nil {
		return err
	}
	opts.customFields = make(map[int64]*CustomField, len(fields))
	for _, field := range fields {
		opts.customFields[field.ID] = field
	}

	walkCustomFieldFilters(opts.parsedFilters, func(f *taskFilter) {
		if f.customFieldID == 0 {
			return
		}
		if field := opts.customFields[f.customFieldID]; field != nil {
			f.customFieldType = field.FieldType
		} else {
			f.customFieldType = CustomFieldTypeText
		}
	})
	return nil
}

func customFieldSortColumn(opts *taskSearchOptions, fieldID int64) string {
	if opts != nil && opts.customFields != nil {
		if field := opts.customFields[fieldID]; field != nil {
			switch field.FieldType {
			case CustomFieldTypeNumber:
				return "number_value"
			case CustomFieldTypeDate:
				return "date_value"
			case CustomFieldTypeSelect, CustomFieldTypeText:
				return "text_value"
			}
		}
	}
	return "text_value"
}

func addCustomFieldSortJoins(query *xorm.Session, opts *taskSearchOptions) *xorm.Session {
	if query == nil || opts == nil {
		return query
	}
	joined := make(map[int64]struct{})
	for _, param := range opts.sortby {
		if param == nil || param.customFieldID == 0 {
			continue
		}
		if _, ok := joined[param.customFieldID]; ok {
			continue
		}
		joined[param.customFieldID] = struct{}{}
		alias := customValueAlias(param.customFieldID)
		query = query.Join(
			"LEFT",
			"task_custom_field_values "+alias,
			alias+".task_id = tasks.id AND "+alias+".field_id = ?",
			param.customFieldID,
		)
	}
	return query
}

func customFilterRawValues(f *taskFilter) []string {
	raw, _ := f.value.(string)
	if f.comparator == taskFilterComparatorIn || f.comparator == taskFilterComparatorNotIn {
		parts := strings.Split(raw, ",")
		values := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part != "" {
				values = append(values, part)
			}
		}
		return values
	}
	return []string{strings.TrimSpace(raw)}
}

func customFieldInnerCond(f *taskFilter) (builder.Cond, error) {
	values := customFilterRawValues(f)
	if len(values) == 0 {
		return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: f.value}
	}

	switch f.customFieldType {
	case CustomFieldTypeNumber:
		if f.comparator == taskFilterComparatorIn || f.comparator == taskFilterComparatorNotIn {
			numbers := make([]interface{}, 0, len(values))
			for _, value := range values {
				number, err := strconv.ParseFloat(value, 64)
				if err != nil {
					return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: value}
				}
				numbers = append(numbers, number)
			}
			return getFilterCond(&taskFilter{field: "number_value", value: numbers, comparator: taskFilterComparatorIn}, false)
		}
		number, err := strconv.ParseFloat(values[0], 64)
		if err != nil {
			return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: values[0]}
		}
		comparator := f.comparator
		if comparator == taskFilterComparatorNotEquals {
			comparator = taskFilterComparatorEquals
		}
		return getFilterCond(&taskFilter{field: "number_value", value: number, comparator: comparator, isNumeric: true}, false)

	case CustomFieldTypeDate:
		if f.comparator == taskFilterComparatorIn || f.comparator == taskFilterComparatorNotIn {
			dates := make([]interface{}, 0, len(values))
			for _, value := range values {
				date, err := parseTimeFromUserInput(value, time.UTC)
				if err != nil {
					return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: value}
				}
				dates = append(dates, date)
			}
			return getFilterCond(&taskFilter{field: "date_value", value: dates, comparator: taskFilterComparatorIn}, false)
		}
		date, err := parseTimeFromUserInput(values[0], time.UTC)
		if err != nil {
			return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: values[0]}
		}
		comparator := f.comparator
		if comparator == taskFilterComparatorNotEquals {
			comparator = taskFilterComparatorEquals
		}
		return getFilterCond(&taskFilter{field: "date_value", value: date, comparator: comparator}, false)

	case CustomFieldTypeSelect:
		return customSelectInnerCond(f, values)

	default:
		if f.comparator == taskFilterComparatorIn || f.comparator == taskFilterComparatorNotIn {
			textValues := make([]interface{}, 0, len(values))
			for _, value := range values {
				textValues = append(textValues, value)
			}
			return getFilterCond(&taskFilter{field: "text_value", value: textValues, comparator: taskFilterComparatorIn}, false)
		}
		comparator := f.comparator
		if comparator == taskFilterComparatorNotEquals {
			comparator = taskFilterComparatorEquals
		}
		return getFilterCond(&taskFilter{field: "text_value", value: values[0], comparator: comparator}, false)
	}
}

func customSelectInnerCond(f *taskFilter, values []string) (builder.Cond, error) {
	switch f.comparator {
	case taskFilterComparatorLike:
		return getFilterCond(&taskFilter{
			field:      "text_value",
			value:      values[0],
			comparator: taskFilterComparatorLike,
		}, false)
	case taskFilterComparatorIn, taskFilterComparatorNotIn:
		textValues := make([]string, 0, len(values))
		optionIDs := make([]int64, 0, len(values))
		for _, value := range values {
			textValues = append(textValues, value)
			if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
				optionIDs = append(optionIDs, id)
			}
		}
		conditions := []builder.Cond{builder.In("text_value", textValues)}
		if len(optionIDs) > 0 {
			conditions = append(conditions, builder.In("option_id", optionIDs))
		}
		return builder.Or(conditions...), nil
	default:
		value := values[0]
		conditions := []builder.Cond{builder.Eq{"text_value": value}}
		if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
			conditions = append(conditions, builder.Eq{"option_id": id})
		}
		if f.comparator == taskFilterComparatorGreater ||
			f.comparator == taskFilterComparatorGreateEquals ||
			f.comparator == taskFilterComparatorLess ||
			f.comparator == taskFilterComparatorLessEquals {
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, ErrInvalidTaskFilterValue{Field: f.field, Value: value}
			}
			return getFilterCond(&taskFilter{field: "option_id", value: id, comparator: f.comparator, isNumeric: true}, false)
		}
		return builder.Or(conditions...), nil
	}
}

func buildCustomFieldFilterCond(f *taskFilter, taskAlias string, includeNulls bool) (builder.Cond, error) {
	inner, err := customFieldInnerCond(f)
	if err != nil {
		return nil, err
	}

	base := builder.And(
		builder.Expr("task_custom_field_values.task_id = "+taskAlias+".id"),
		builder.Eq{"task_custom_field_values.field_id": f.customFieldID},
	)
	matchingSubquery := builder.Select("1").
		From("task_custom_field_values").
		Where(builder.And(base, inner))

	var cond builder.Cond = builder.Exists(matchingSubquery)
	if f.comparator == taskFilterComparatorNotEquals || f.comparator == taskFilterComparatorNotIn {
		cond = builder.NotExists(matchingSubquery)
	}

	if includeNulls {
		missingSubquery := builder.Select("1").
			From("task_custom_field_values").
			Where(base)
		cond = builder.Or(cond, builder.NotExists(missingSubquery))
	}
	return cond, nil
}

func customSortNullClause(columnPart string, order sortOrder) string {
	if db.Type() == schemas.MYSQL {
		return columnPart + " IS NULL, " + columnPart + " " + order.String()
	}
	if db.Type() == schemas.POSTGRES || db.Type() == schemas.SQLITE {
		return columnPart + " " + order.String() + " NULLS LAST"
	}
	return columnPart + " " + order.String()
}
