import {toValue, type MaybeRefOrGetter} from 'vue'
import {mutationOptions, queryOptions, useMutation} from '@tanstack/vue-query'

import {
	customFieldsDelete,
	customFieldsUsage,
	customFieldsUpdate,
	projectCustomFieldsCreate,
	projectCustomFieldsExportCsv,
	projectCustomFieldsList,
	tasksCustomFieldValuesUpdate,
} from '@/client/generated'
import type {
	CustomField,
	CustomFieldUsage,
	TaskCustomFieldValueInput,
} from '@/client/generated'
import {queryClient} from '@/client/queryClient'
import {fetchAllPages} from './fetchAllPages'
import {taskKeys} from './tasks'
import {expectBlob} from './blobResponse'
import {downloadBlob} from '@/helpers/downloadBlob'
import {success} from '@/message'
import {i18n} from '@/i18n'

export const customFieldKeys = {
	all: ['custom-fields'] as const,
	project: (projectId: number) => [...customFieldKeys.all, 'project', projectId] as const,
	usage: (fieldId: number) => [...customFieldKeys.all, 'usage', fieldId] as const,
}

export type CustomFieldDraftOption = {
	id?: number
	title: string
	position?: number
}

export type CustomFieldDraft = {
	id?: number
	title: string
	type: NonNullable<CustomField['type']>
	position?: number
	options: CustomFieldDraftOption[]
}

export type TaskCustomFieldValueInputPayload = TaskCustomFieldValueInput

export function createCustomFieldDraft(): CustomFieldDraft {
	return {
		title: '',
		type: 'text',
		position: 0,
		options: [],
	}
}

export function customFieldsQuery(projectId: MaybeRefOrGetter<number>) {
	const id = toValue(projectId)
	return queryOptions({
		queryKey: customFieldKeys.project(id),
		queryFn: async (): Promise<CustomField[]> => fetchAllPages(async page =>
			(await projectCustomFieldsList({
				path: {project: id},
				query: {page, per_page: 50},
			})).data,
		),
		staleTime: 60 * 1000,
	})
}

export function customFieldUsageQuery(fieldId: number | null) {
	return queryOptions({
		queryKey: customFieldKeys.usage(fieldId ?? 0),
		enabled: fieldId !== null && fieldId > 0,
		queryFn: async (): Promise<CustomFieldUsage> =>
			(await customFieldsUsage({path: {id: fieldId as number}})).data,
		staleTime: 10 * 1000,
	})
}

function invalidateProjectFields(projectId: number) {
	return queryClient.invalidateQueries({queryKey: customFieldKeys.project(projectId)})
}

export function createCustomFieldMutationOptions(projectId: MaybeRefOrGetter<number>) {
	return mutationOptions({
		mutationFn: async (draft: CustomFieldDraft) =>
			(await projectCustomFieldsCreate({
				path: {project: toValue(projectId)},
				body: {
					title: draft.title,
					type: draft.type,
					position: draft.position ?? 0,
					options: draft.type === 'select'
						? draft.options.map((option, index) => ({
							id: option.id,
							title: option.title,
							position: option.position ?? (index + 1) * 1024,
						}))
						: [],
				},
			})).data,
		onSuccess: async field => {
			await invalidateProjectFields(toValue(projectId))
			queryClient.invalidateQueries({queryKey: taskKeys.allLists})
			queryClient.invalidateQueries({queryKey: taskKeys.lists})
			success({message: i18n.global.t('customFields.created')})
			return field
		},
	})
}

export function useCreateCustomFieldMutation(projectId: MaybeRefOrGetter<number>) {
	return useMutation(createCustomFieldMutationOptions(projectId))
}

export function updateCustomFieldMutationOptions(projectId: MaybeRefOrGetter<number>) {
	return mutationOptions({
		mutationFn: async ({id, draft}: {id: number, draft: CustomFieldDraft}) =>
			(await customFieldsUpdate({
				path: {id},
				body: {
					title: draft.title,
					type: draft.type,
					position: draft.position ?? 0,
					options: draft.type === 'select'
						? draft.options.map((option, index) => ({
							id: option.id,
							title: option.title,
							position: option.position ?? (index + 1) * 1024,
						}))
						: [],
				},
			})).data,
		onSuccess: async () => {
			await invalidateProjectFields(toValue(projectId))
			queryClient.invalidateQueries({queryKey: taskKeys.allLists})
			queryClient.invalidateQueries({queryKey: taskKeys.lists})
			success({message: i18n.global.t('customFields.updated')})
		},
	})
}

export function useUpdateCustomFieldMutation(projectId: MaybeRefOrGetter<number>) {
	return useMutation(updateCustomFieldMutationOptions(projectId))
}

export function deleteCustomFieldMutationOptions(projectId: MaybeRefOrGetter<number>) {
	return mutationOptions({
		mutationFn: async (fieldId: number) => {
			await customFieldsDelete({path: {id: fieldId}})
		},
		onSuccess: async (_data, fieldId) => {
			queryClient.removeQueries({queryKey: customFieldKeys.usage(fieldId)})
			await invalidateProjectFields(toValue(projectId))
			queryClient.invalidateQueries({queryKey: taskKeys.allLists})
			queryClient.invalidateQueries({queryKey: taskKeys.lists})
			success({message: i18n.global.t('customFields.deleted')})
		},
	})
}

export function useDeleteCustomFieldMutation(projectId: MaybeRefOrGetter<number>) {
	return useMutation(deleteCustomFieldMutationOptions(projectId))
}

export function setTaskCustomFieldValuesMutationOptions() {
	return mutationOptions({
		mutationFn: async ({taskId, values}: {
			taskId: number
			values: TaskCustomFieldValueInputPayload[]
		}) =>
			(await tasksCustomFieldValuesUpdate({
				path: {task: taskId},
				body: {values},
			})).data,
		onSuccess: async (_result, {taskId}) => {
			await queryClient.invalidateQueries({queryKey: [...taskKeys.details, taskId]})
			queryClient.invalidateQueries({queryKey: taskKeys.allLists})
			queryClient.invalidateQueries({queryKey: taskKeys.lists})
		},
	})
}

export function useSetTaskCustomFieldValuesMutation() {
	return useMutation(setTaskCustomFieldValuesMutationOptions())
}

export async function downloadProjectCustomFieldsCSV(
	projectId: number,
	query?: Parameters<typeof projectCustomFieldsExportCsv>[0]['query'],
) {
	const {data} = await projectCustomFieldsExportCsv({
		path: {project: projectId},
		query,
		parseAs: 'blob',
	})
	const blob = expectBlob(data, 'Custom fields CSV')
	const url = URL.createObjectURL(blob)
	downloadBlob(url, `project-${projectId}-custom-fields.csv`)
	setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

export function customFieldFilterName(fieldId: number): string {
	return `custom_field_${fieldId}`
}

export function customFieldSortName(fieldId: number): string {
	return customFieldFilterName(fieldId)
}
