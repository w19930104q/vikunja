<template>
	<div class="custom-field-filter-builder">
		<div class="custom-field-filter-builder__title">
			<Icon icon="filter" />
			{{ $t('customFields.filterBuilder') }}
		</div>
		<div class="custom-field-filter-builder__row">
			<div class="control custom-field-filter-builder__field">
				<div class="select is-fullwidth">
					<select
						v-model.number="selectedFieldId"
						:aria-label="$t('customFields.name')"
					>
						<option
							v-for="customField in fields"
							:key="customField.id"
							:value="customField.id"
						>
							{{ customField.title }}
						</option>
					</select>
				</div>
			</div>
			<div class="control custom-field-filter-builder__operator">
				<div class="select is-fullwidth">
					<select
						v-model="operator"
						:aria-label="$t('customFields.filterOperator')"
					>
						<option
							v-for="op in operatorOptions"
							:key="op"
							:value="op"
						>
							{{ operatorLabel(op) }}
						</option>
					</select>
				</div>
			</div>

			<input
				v-if="field?.type === 'text'"
				v-model="textValue"
				type="text"
				class="input custom-field-filter-builder__value"
				:placeholder="$t('customFields.placeholder.text')"
				@keydown.enter.prevent="apply"
			>
			<input
				v-else-if="field?.type === 'number'"
				v-model.number="numberValue"
				type="number"
				step="any"
				class="input custom-field-filter-builder__value"
				:placeholder="$t('customFields.placeholder.number')"
				@keydown.enter.prevent="apply"
			>
			<input
				v-else-if="field?.type === 'date'"
				v-model="dateValue"
				type="date"
				class="input custom-field-filter-builder__value"
				@keydown.enter.prevent="apply"
			>
			<div
				v-else-if="field?.type === 'select'"
				class="select is-fullwidth custom-field-filter-builder__value"
			>
				<select
					v-model.number="optionId"
					:aria-label="$t('customFields.options')"
				>
					<option
						v-for="option in optionOptions"
						:key="option.value"
						:value="option.value"
					>
						{{ option.label }}
					</option>
				</select>
			</div>

			<XButton
				variant="secondary"
				icon="plus"
				class="custom-field-filter-builder__apply"
				@click="apply"
			>
				{{ $t('customFields.filterAdd') }}
			</XButton>
		</div>
		<p
			v-if="error"
			class="help is-danger"
			role="alert"
		>
			{{ error }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useQuery} from '@tanstack/vue-query'

import Icon from '@/components/misc/Icon'
import XButton from '@/components/input/Button.vue'
import {customFieldsQuery, customFieldFilterName} from '@/client/queries/customFields'
import type {CustomField} from '@/client/generated'

const props = defineProps<{
	projectId: number
}>()

const emit = defineEmits<{
	apply: [expression: string]
}>()

const {t} = useI18n({useScope: 'global'})

const fieldsQuery = useQuery(computed(() => customFieldsQuery(props.projectId)))
const fields = computed<CustomField[]>(() => fieldsQuery.data.value ?? [])

const selectedFieldId = ref<number | null>(null)
watch(fields, allFields => {
	if (selectedFieldId.value === null && allFields.length > 0 && allFields[0].id !== undefined) {
		selectedFieldId.value = allFields[0].id
	}
}, {immediate: true})

const field = computed(() => fields.value.find(item => item.id === selectedFieldId.value) ?? null)

type ComparisonOperator = '=' | '!=' | 'like' | '>' | '>=' | '<' | '<='
const operator = ref<ComparisonOperator>('=')

const operatorsByType: Record<NonNullable<CustomField['type']>, ComparisonOperator[]> = {
	text: ['=', '!=', 'like'],
	number: ['=', '!=', '>', '>=', '<', '<='],
	date: ['=', '!=', '>', '>=', '<', '<='],
	select: ['=', '!='],
}

const operatorOptions = computed<ComparisonOperator[]>(() =>
	field.value?.type ? operatorsByType[field.value.type] : ['='],
)

watch(field, () => {
	operator.value = '='
})

const textValue = ref('')
const numberValue = ref<number | ''>('')
const dateValue = ref('')
const optionId = ref<number | ''>('')
const error = ref('')

watch(() => props.projectId, () => {
	selectedFieldId.value = null
	operator.value = '='
	textValue.value = ''
	numberValue.value = ''
	dateValue.value = ''
	optionId.value = ''
	error.value = ''
})

const optionOptions = computed(() => [
	{value: '', label: t('misc.notSet')},
	...(field.value?.options ?? []).map(option => ({
		value: option.id ?? 0,
		label: option.title ?? String(option.id ?? ''),
	})),
])

function operatorLabel(op: ComparisonOperator): string {
	if (op === 'like') return t('filters.query.help.operators.like')
	if (op === '!=') return '≠'
	if (op === '>=') return '≥'
	if (op === '<=') return '≤'
	return op
}

function quoteValue(value: string): string {
	const escaped = value.replaceAll('\\', '\\\\').replaceAll('\'', '\\\'')
	return `'${escaped}'`
}

function apply() {
	error.value = ''
	const currentField = field.value
	if (!currentField?.id) {
		error.value = t('customFields.filterChooseField')
		return
	}

	const fieldName = customFieldFilterName(currentField.id)
	let expression = ''

	switch (currentField.type) {
		case 'text': {
			const value = textValue.value.trim()
			if (!value) {
				error.value = t('customFields.filterNeedValue')
				return
			}
			expression = `${fieldName} ${operator.value} ${quoteValue(value)}`
			break
		}
		case 'number': {
			if (numberValue.value === '' || Number.isNaN(Number(numberValue.value))) {
				error.value = t('customFields.filterNeedValue')
				return
			}
			expression = `${fieldName} ${operator.value} ${Number(numberValue.value)}`
			break
		}
		case 'date': {
			if (!dateValue.value) {
				error.value = t('customFields.filterNeedValue')
				return
			}
			expression = `${fieldName} ${operator.value} ${dateValue.value}`
			break
		}
		case 'select': {
			if (optionId.value === '' || optionId.value === null || optionId.value === 0) {
				error.value = t('customFields.filterNeedValue')
				return
			}
			const op = operator.value === '!=' ? '!=' : '='
			expression = `${fieldName} ${op} ${optionId.value}`
			break
		}
	}

	emit('apply', expression)
	textValue.value = ''
	numberValue.value = ''
	dateValue.value = ''
	optionId.value = ''
}
</script>

<style lang="scss" scoped>
.custom-field-filter-builder {
	border: 1px solid var(--grey-200);
	border-radius: $radius;
	padding: .75rem;
	margin-block-end: .75rem;
	background: var(--scheme-main);
}

.custom-field-filter-builder__title {
	display: flex;
	align-items: center;
	gap: .5rem;
	font-size: .85rem;
	font-weight: 700;
	margin-block-end: .625rem;
	color: var(--grey-700);
}

.custom-field-filter-builder__row {
	display: flex;
	flex-wrap: wrap;
	gap: .5rem;
	align-items: center;
}

.custom-field-filter-builder__field {
	flex: 1 1 10rem;
	min-inline-size: 9rem;
}

.custom-field-filter-builder__operator {
	flex: 0 0 5.5rem;
}

.custom-field-filter-builder__value {
	flex: 1 1 10rem;
	min-inline-size: 9rem;
}

.custom-field-filter-builder__apply {
	flex: 0 0 auto;
}
</style>
