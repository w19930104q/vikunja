<template>
	<CreateEdit
		:title="$t('customFields.settingsTitle')"
		:has-primary-action="false"
		:wide="true"
	>
		<ErrorMessage v-if="fieldsQuery.error.value" />
		<Message v-else-if="!isAdmin">
			{{ $t('customFields.onlyAdmins') }}
		</Message>

		<div class="custom-fields-toolbar">
			<XButton
				v-if="isAdmin"
				icon="plus"
				@click="openCreate"
			>
				{{ $t('customFields.add') }}
			</XButton>
			<XButton
				icon="download"
				variant="secondary"
				:loading="exporting"
				@click="exportCSV"
			>
				{{ $t('customFields.exportCsv') }}
			</XButton>
		</div>

		<div
			v-if="editorOpen && isAdmin"
			class="custom-field-editor"
		>
			<h3 class="custom-field-editor__title">
				{{ editingId === null ? $t('customFields.create') : $t('customFields.edit') }}
			</h3>

			<div class="field">
				<label
					class="label"
					for="custom-field-title"
				>
					{{ $t('customFields.name') }}
				</label>
				<div class="control">
					<input
						id="custom-field-title"
						v-model="draft.title"
						type="text"
						class="input"
						maxlength="250"
						:placeholder="$t('customFields.name')"
					>
				</div>
			</div>

			<div class="field">
				<label
					class="label"
					for="custom-field-type"
				>
					{{ $t('customFields.type') }}
				</label>
				<div class="control">
					<div class="select">
						<select
							id="custom-field-type"
							v-model="draft.type"
							:disabled="editingId !== null"
						>
							<option
								v-for="type in fieldTypes"
								:key="type"
								:value="type"
							>
								{{ $t(`customFields.types.${type}`) }}
							</option>
						</select>
					</div>
				</div>
			</div>

			<div
				v-if="draft.type === 'select'"
				class="field"
			>
				<label class="label">
					{{ $t('customFields.options') }}
				</label>
				<div class="custom-field-options">
					<div
						v-for="(option, index) in draft.options"
						:key="index"
						class="custom-field-option-row"
					>
						<input
							v-model="option.title"
							type="text"
							class="input"
							maxlength="250"
							:placeholder="$t('customFields.optionPlaceholder')"
						>
						<BaseButton
							class="button is-danger is-light"
							:aria-label="$t('misc.delete')"
							@click="removeOption(index)"
						>
							<Icon icon="times" />
						</BaseButton>
					</div>
					<XButton
						icon="plus"
						variant="tertiary"
						@click="addOption"
					>
						{{ $t('customFields.addOption') }}
					</XButton>
				</div>
			</div>

			<p
				v-if="formError"
				class="help is-danger"
				role="alert"
			>
				{{ formError }}
			</p>

			<div class="custom-field-editor__actions">
				<XButton
					variant="secondary"
					@click="closeEditor"
				>
					{{ $t('customFields.cancel') }}
				</XButton>
				<XButton
					variant="primary"
					:loading="createMutation.isPending.value || updateMutation.isPending.value"
					@click="saveField"
				>
					{{ $t('customFields.save') }}
				</XButton>
			</div>
		</div>

		<p
			v-if="!fieldsQuery.isPending.value && fields.length === 0"
			class="has-text-grey custom-fields-empty"
		>
			{{ $t('customFields.empty') }}
		</p>

		<div
			v-if="fields.length > 0"
			class="has-horizontal-overflow"
		>
			<table class="table is-striped is-hoverable is-fullwidth">
				<thead>
					<tr>
						<th>{{ $t('customFields.name') }}</th>
						<th>{{ $t('customFields.type') }}</th>
						<th>{{ $t('customFields.options') }}</th>
						<th class="has-text-end">
							{{ $t('project.views.actions') }}
						</th>
					</tr>
				</thead>
				<tbody>
					<tr
						v-for="field in fields"
						:key="field.id"
					>
						<td>{{ field.title }}</td>
						<td>{{ $t(`customFields.types.${field.type ?? 'text'}`) }}</td>
						<td>
							<span
								v-for="option in field.options ?? []"
								:key="option.id"
								class="custom-field-option-tag"
							>
								{{ option.title }}
							</span>
						</td>
						<td class="has-text-end">
							<XButton
								v-if="isAdmin"
								icon="pen"
								variant="tertiary"
								:aria-label="$t('menu.edit')"
								@click="openEdit(field)"
							/>
							<XButton
								v-if="isAdmin"
								icon="trash-alt"
								danger
								variant="tertiary"
								:aria-label="$t('misc.delete')"
								@click="askDelete(field)"
							/>
						</td>
					</tr>
				</tbody>
			</table>
		</div>

		<Modal
			:enabled="deleteModalOpen"
			@close="closeDelete"
		>
			<template #header>
				<span>{{ $t('customFields.deleteTitle') }}</span>
			</template>
			<template #text>
				<Loading
					v-if="usageQuery.isPending.value"
					variant="default"
					class="is-loading-small"
				/>
				<p
					v-else
					class="custom-field-delete-warning"
				>
					{{ $t('customFields.deleteWarning', {count: usageQuery.data.value?.task_count ?? 0}) }}
				</p>
				<p class="has-text-weight-bold">
					{{ deleteTarget?.title }}
				</p>
			</template>
			<template #actions>
				<XButton
					variant="tertiary"
					@click="closeDelete"
				>
					{{ $t('misc.cancel') }}
				</XButton>
				<XButton
					danger
					variant="primary"
					:loading="deleteMutation.isPending.value"
					@click="confirmDelete"
				>
					{{ $t('customFields.deleteConfirm') }}
				</XButton>
			</template>
		</Modal>
	</CreateEdit>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {useTitle} from '@vueuse/core'
import {useQuery} from '@tanstack/vue-query'

import CreateEdit from '@/components/misc/CreateEdit.vue'
import ErrorMessage from '@/components/misc/Error.vue'
import Message from '@/components/misc/Message.vue'
import Loading from '@/components/misc/Loading.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import XButton from '@/components/input/Button.vue'

import {useProject} from '@/composables/useProject'
import {PERMISSIONS} from '@/constants/permissions'
import {error} from '@/message'
import type {CustomField} from '@/client/generated'
import {
	createCustomFieldDraft,
	customFieldsQuery,
	customFieldUsageQuery,
	downloadProjectCustomFieldsCSV,
	useCreateCustomFieldMutation,
	useDeleteCustomFieldMutation,
	useUpdateCustomFieldMutation,
	type CustomFieldDraft,
} from '@/client/queries/customFields'

const props = defineProps<{
	projectId: number
}>()

const {t} = useI18n({useScope: 'global'})
useTitle(t('customFields.settingsTitle'))

const {project} = useProject(() => props.projectId)
const isAdmin = computed(() => project.value.max_permission === PERMISSIONS.ADMIN)

const projectId = () => props.projectId
const fieldsQuery = useQuery(computed(() => customFieldsQuery(projectId)))
const fields = computed<CustomField[]>(() => fieldsQuery.data.value ?? [])

const createMutation = useCreateCustomFieldMutation(projectId)
const updateMutation = useUpdateCustomFieldMutation(projectId)
const deleteMutation = useDeleteCustomFieldMutation(projectId)

const fieldTypes: NonNullable<CustomField['type']>[] = ['text', 'number', 'select', 'date']

const editorOpen = ref(false)
const editingId = ref<number | null>(null)
const draft = ref<CustomFieldDraft>(createCustomFieldDraft())
const formError = ref('')
const exporting = ref(false)

const deleteModalOpen = ref(false)
const deleteTarget = ref<CustomField | null>(null)
const usageQuery = useQuery(computed(() => customFieldUsageQuery(deleteTarget.value?.id ?? null)))

function openCreate() {
	editingId.value = null
	draft.value = createCustomFieldDraft()
	formError.value = ''
	editorOpen.value = true
}

function openEdit(field: CustomField) {
	editingId.value = field.id ?? null
	draft.value = {
		id: field.id,
		title: field.title ?? '',
		type: field.type ?? 'text',
		position: field.position ?? 0,
		options: (field.options ?? []).map(option => ({
			id: option.id,
			title: option.title ?? '',
			position: option.position ?? 0,
		})),
	}
	formError.value = ''
	editorOpen.value = true
}

function closeEditor() {
	editorOpen.value = false
	formError.value = ''
}

function addOption() {
	draft.value.options.push({
		title: '',
		position: (draft.value.options.length + 1) * 1024,
	})
}

function removeOption(index: number) {
	draft.value.options.splice(index, 1)
}

function validateDraft(): string {
	if (!draft.value.title.trim()) {
		return t('customFields.requiredName')
	}
	if (draft.value.type === 'select') {
		if (draft.value.options.length === 0 || draft.value.options.some(option => !option.title.trim())) {
			return t('customFields.selectRequiresOption')
		}
		const titles = draft.value.options.map(option => option.title.trim().toLowerCase())
		if (new Set(titles).size !== titles.length) {
			return t('customFields.uniqueOptions')
		}
	}
	return ''
}

async function saveField() {
	formError.value = validateDraft()
	if (formError.value) {
		return
	}

	const payload: CustomFieldDraft = {
		...draft.value,
		title: draft.value.title.trim(),
		options: draft.value.type === 'select'
			? draft.value.options.map((option, index) => ({
				...option,
				title: option.title.trim(),
				position: option.position || (index + 1) * 1024,
			}))
			: [],
	}

	try {
		if (editingId.value === null) {
			await createMutation.mutateAsync(payload)
		} else {
			await updateMutation.mutateAsync({id: editingId.value, draft: payload})
		}
		closeEditor()
	} catch (cause) {
		error(cause)
	}
}

function askDelete(field: CustomField) {
	deleteTarget.value = field
	deleteModalOpen.value = true
}

function closeDelete() {
	deleteModalOpen.value = false
	deleteTarget.value = null
}

async function confirmDelete() {
	const fieldId = deleteTarget.value?.id
	if (!fieldId) {
		return
	}
	try {
		await deleteMutation.mutateAsync(fieldId)
		closeDelete()
	} catch (cause) {
		error(cause)
	}
}

async function exportCSV() {
	exporting.value = true
	try {
		await downloadProjectCustomFieldsCSV(projectId())
	} catch (cause) {
		error(cause)
	} finally {
		exporting.value = false
	}
}
</script>

<style lang="scss" scoped>
.custom-fields-toolbar {
	display: flex;
	justify-content: space-between;
	gap: .5rem;
	margin-block-end: 1rem;
	flex-wrap: wrap;
}

.custom-fields-empty {
	margin-block: 1rem;
}

.custom-field-editor {
	border: 1px solid var(--grey-200);
	border-radius: $radius;
	padding: 1rem;
	margin-block-end: 1.5rem;
	background: var(--scheme-main);
}

.custom-field-editor__title {
	margin-block-end: 1rem;
	font-size: 1.1rem;
	font-weight: 700;
}

.custom-field-editor__actions {
	display: flex;
	justify-content: flex-end;
	gap: .5rem;
	margin-block-start: 1rem;
}

.custom-field-options {
	display: flex;
	flex-direction: column;
	gap: .5rem;
}

.custom-field-option-row {
	display: flex;
	gap: .5rem;
	align-items: center;
}

.custom-field-option-tag {
	display: inline-block;
	border-radius: 999px;
	background: var(--grey-100);
	padding: .125rem .625rem;
	margin-inline-end: .375rem;
	margin-block-end: .25rem;
	font-size: .8rem;
}

.custom-field-delete-warning {
	margin-block-end: .75rem;
}
</style>
