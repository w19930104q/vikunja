<template>
	<template v-if="fields.length > 0">
		<TaskPropertyRow
			v-for="field in fields"
			:key="field.id"
			:name="`custom-field-${field.id}`"
			:icon="iconFor(field.type)"
			:label="field.title ?? ''"
			:is-set="isFieldSet(field.id!)"
			:can-write="canWrite"
		>
			<CustomFieldValueControl
				:field="field"
				:value="valuesByField[field.id!] ?? null"
				:task-id="task.id ?? 0"
				:can-write="canWrite"
			/>
		</TaskPropertyRow>
	</template>

	<TaskPropertyRow
		v-else-if="canWrite"
		name="custom-fields-manage"
		icon="sliders-h"
		:label="$t('customFields.title')"
		:is-set="false"
		:can-write="true"
	>
		<RouterLink
			class="custom-fields-manage-link"
			:to="{name: 'project.settings.customFields', params: {projectId: task.project_id}}"
		>
			{{ $t('customFields.manage') }}
		</RouterLink>
	</TaskPropertyRow>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import type {IconProp} from '@fortawesome/fontawesome-svg-core'

import TaskPropertyRow from './TaskPropertyRow.vue'
import CustomFieldValueControl from './CustomFieldValueControl.vue'
import {customFieldsQuery} from '@/client/queries/customFields'
import type {CustomField, Task} from '@/client/generated'

const props = defineProps<{
	task: Task
	canWrite: boolean
}>()

const fieldsQuery = useQuery(computed(() => customFieldsQuery(props.task.project_id ?? 0)))
const fields = computed<CustomField[]>(() => fieldsQuery.data.value ?? [])

const valuesByField = computed<Record<number, NonNullable<Task['custom_fields']>[number]>>(() => {
	const result: Record<number, NonNullable<Task['custom_fields']>[number]> = {}
	for (const value of props.task.custom_fields ?? []) {
		if (value.field_id !== undefined) {
			result[value.field_id] = value
		}
	}
	return result
})

function isFieldSet(fieldId: number): boolean {
	const value = valuesByField.value[fieldId]
	if (!value) return false
	return Boolean(
		value.text_value ||
		value.number_value !== undefined && value.number_value !== null ||
		value.date_value ||
		(value.option_id && value.option_id > 0),
	)
}

function iconFor(type: CustomField['type']): IconProp {
	switch (type) {
		case 'number':
			return 'hashtag'
		case 'select':
			return 'list-ul'
		case 'date':
			return 'calendar'
		case 'text':
		default:
			return 'font'
	}
}
</script>

<style lang="scss" scoped>
.custom-fields-manage-link {
	color: var(--primary);
	font-weight: 500;
}
</style>
