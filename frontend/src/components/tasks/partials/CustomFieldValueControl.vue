<template>
	<span
		v-if="!canWrite"
		class="custom-field-readonly"
		:class="{'is-legacy': isLegacy}"
	>
		{{ displayValue || '—' }}
	</span>

	<input
		v-else-if="field.type === 'text'"
		v-model="textValue"
		type="text"
		class="input custom-field-control"
		:placeholder="$t('customFields.placeholder.text')"
		:disabled="mutation.isPending.value"
		@change="saveText"
	>

	<input
		v-else-if="field.type === 'number'"
		v-model.number="numberValue"
		type="number"
		step="any"
		class="input custom-field-control"
		:placeholder="$t('customFields.placeholder.number')"
		:disabled="mutation.isPending.value"
		@change="saveNumber"
	>

	<input
		v-else-if="field.type === 'date'"
		v-model="dateValue"
		type="date"
		class="input custom-field-control"
		:disabled="mutation.isPending.value"
		@change="saveDate"
	>

	<FormSelect
		v-else-if="field.type === 'select'"
		:model-value="selectModel"
		:options="selectOptions"
		:disabled="mutation.isPending.value"
		:aria-label="field.title"
		flat
		@update:modelValue="saveSelect"
	/>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'

import FormSelect from '@/components/input/FormSelect.vue'
import {useSetTaskCustomFieldValuesMutation} from '@/client/queries/customFields'
import type {CustomField, TaskCustomFieldValue, TaskCustomFieldValueInput} from '@/client/generated'
import {error} from '@/message'

const props = defineProps<{
	field: CustomField
	value?: TaskCustomFieldValue | null
	taskId: number
	canWrite: boolean
}>()

const {t} = useI18n({useScope: 'global'})
const mutation = useSetTaskCustomFieldValuesMutation()

const textValue = ref('')
const numberValue = ref<number | ''>('')
const dateValue = ref('')

function syncFromValue() {
	textValue.value = props.value?.text_value ?? ''
	numberValue.value = props.value?.number_value ?? ''
	dateValue.value = props.value?.date_value?.slice(0, 10) ?? ''
}

watch(() => props.value, syncFromValue, {immediate: true})

const displayValue = computed(() => props.value?.display_value ?? props.value?.text_value ?? '')
const isLegacy = computed(() => props.field.type === 'select' && (props.value?.option_id ?? 0) === 0 && Boolean(props.value?.text_value))

const selectModel = computed<string | number>(() => {
	if (props.value?.option_id && props.value.option_id > 0) {
		return props.value.option_id
	}
	if (isLegacy.value) {
		return 0
	}
	return ''
})

const selectOptions = computed(() => {
	const options: Array<{value: string | number, label: string, disabled?: boolean}> = [
		{value: '', label: t('misc.notSet')},
	]
	if (isLegacy.value && props.value?.text_value) {
		options.push({
			value: 0,
			label: `${props.value.text_value} (${t('customFields.legacyOption')})`,
			disabled: true,
		})
	}
	for (const option of props.field.options ?? []) {
		if (option.id === undefined) continue
		options.push({value: option.id, label: option.title ?? String(option.id)})
	}
	return options
})

async function save(values: TaskCustomFieldValueInput[]) {
	try {
		await mutation.mutateAsync({taskId: props.taskId, values})
	} catch (cause) {
		error(cause)
	}
}

function saveText() {
	const value = textValue.value.trim()
	if (!value) {
		void save([{field_id: props.field.id!, clear: true}])
		return
	}
	void save([{field_id: props.field.id!, text_value: value}])
}

function saveNumber() {
	if (numberValue.value === '' || Number.isNaN(Number(numberValue.value))) {
		void save([{field_id: props.field.id!, clear: true}])
		return
	}
	void save([{field_id: props.field.id!, number_value: Number(numberValue.value)}])
}

function saveDate() {
	if (!dateValue.value) {
		void save([{field_id: props.field.id!, clear: true}])
		return
	}
	void save([{field_id: props.field.id!, date_value: `${dateValue.value}T00:00:00.000Z`}])
}

function saveSelect(value: string | number) {
	if (value === '') {
		void save([{field_id: props.field.id!, clear: true}])
		return
	}
	if (typeof value === 'number' && value > 0) {
		void save([{field_id: props.field.id!, option_id: value}])
	}
}
</script>

<style lang="scss" scoped>
.custom-field-control {
	inline-size: 100%;
}

.custom-field-readonly {
	color: var(--text);
	overflow-wrap: anywhere;

	&.is-legacy {
		color: var(--warning, #b8860b);
		font-style: italic;
	}
}
</style>
