import {useMutation} from '@tanstack/vue-query'

import {
	taskTemplatesCreate,
	taskTemplatesCreateTask,
	taskTemplatesDelete,
	taskTemplatesList,
	taskTemplatesUpdate,
} from '@/client/generated'
import type {TaskTemplate, TaskTemplateWritable} from '@/client/generated'
import {queryClient} from '@/client/queryClient'
import {i18n} from '@/i18n'

import {contextMutationOptions} from './contextMutation'
import {fetchAllPages} from './fetchAllPages'
import {labelKeys} from './labels'
import {taskKeys} from './tasks'

export type TaskTemplateResponse = TaskTemplate & Required<Pick<TaskTemplate, 'id' | 'title'>>

export type CreateTaskTemplateInput = TaskTemplateWritable
export type UpdateTaskTemplateInput = Required<Pick<TaskTemplate, 'id'>> & TaskTemplateWritable
export type CreateTaskFromTemplateInput = {
	templateId: number
	projectId: number
	title?: string
	description?: string
}

export const taskTemplateKeys = {
	all: ['task-templates'] as const,
	list: () => [...taskTemplateKeys.all, 'list'] as const,
	detail: (id: number) => [...taskTemplateKeys.all, 'detail', id] as const,
}

export function normalizeTaskTemplate(template: TaskTemplate): TaskTemplateResponse {
	if (typeof template.id !== 'number') {
		throw new Error('Task template response is missing an id')
	}
	return {
		...template,
		id: template.id,
		title: template.title ?? '',
		labels: template.labels ?? [],
	}
}

async function fetchAllTaskTemplates(): Promise<TaskTemplateResponse[]> {
	const templates = await fetchAllPages<TaskTemplate>(async page =>
		(await taskTemplatesList({query: {page}})).data,
	)
	return templates.map(normalizeTaskTemplate)
}

export function taskTemplatesQuery() {
	return {
		queryKey: taskTemplateKeys.list(),
		queryFn: fetchAllTaskTemplates,
		staleTime: 60 * 1000,
	}
}

export function ensureTaskTemplates(): Promise<TaskTemplateResponse[]> {
	return queryClient.ensureQueryData(taskTemplatesQuery())
}

export function refreshTaskTemplates(): Promise<TaskTemplateResponse[]> {
	return queryClient.fetchQuery({...taskTemplatesQuery(), staleTime: 0})
}

export function getTaskTemplateById(templates: readonly TaskTemplateResponse[], id: number): TaskTemplateResponse | undefined {
	return templates.find(template => template.id === id)
}

export function createTaskTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async (input: CreateTaskTemplateInput) => {
			const {data} = await taskTemplatesCreate({body: input})
			return normalizeTaskTemplate(data)
		},
		onSuccess: (created, _input, client) => {
			client.setQueryData<TaskTemplateResponse[]>(taskTemplateKeys.list(), current =>
				current
					? [...current.filter(template => template.id !== created.id), created]
					: [created],
			)
		},
		onSettled: (_input, client) =>
			client.invalidateQueries({queryKey: taskTemplateKeys.list()}),
		successMessage: () => i18n.global.t('templates.task.createSuccess'),
	})
}

export function updateTaskTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({id, ...body}: UpdateTaskTemplateInput) => {
			const {data} = await taskTemplatesUpdate({path: {id}, body})
			return normalizeTaskTemplate(data)
		},
		onSuccess: (updated, _input, client) => {
			client.setQueryData<TaskTemplateResponse[]>(taskTemplateKeys.list(), current =>
				current?.map(template => template.id === updated.id ? updated : template),
			)
			client.setQueryData(taskTemplateKeys.detail(updated.id), updated)
		},
		onSettled: ({id}, client) => Promise.all([
			client.invalidateQueries({queryKey: taskTemplateKeys.list()}),
			client.invalidateQueries({queryKey: taskTemplateKeys.detail(id)}),
		]),
		successMessage: () => i18n.global.t('templates.task.updateSuccess'),
	})
}

export function deleteTaskTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({id}: {id: number}) => {
			await taskTemplatesDelete({path: {id}})
			return id
		},
		onSuccess: (id, _input, client) => {
			client.setQueryData<TaskTemplateResponse[]>(taskTemplateKeys.list(), current =>
				current?.filter(template => template.id !== id),
			)
			client.removeQueries({queryKey: taskTemplateKeys.detail(id)})
		},
		onSettled: (_input, client) =>
			client.invalidateQueries({queryKey: taskTemplateKeys.list()}),
		successMessage: () => i18n.global.t('templates.task.deleteSuccess'),
	})
}

export function createTaskFromTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({templateId, projectId, ...body}: CreateTaskFromTemplateInput) => {
			const {data} = await taskTemplatesCreateTask({
				path: {id: templateId},
				body: {project_id: projectId, ...body},
			})
			if (!data.task) {
				throw new Error('Task template instantiation response is missing the task')
			}
			return data.task
		},
		onSettled: (_input, client) => Promise.all([
			client.invalidateQueries({queryKey: taskKeys.all}),
			client.invalidateQueries({queryKey: labelKeys.all}),
		]),
		successMessage: () => i18n.global.t('templates.task.createTaskSuccess'),
	})
}

export function useCreateTaskTemplateMutation() {
	return useMutation(createTaskTemplateMutationOptions())
}

export function useUpdateTaskTemplateMutation() {
	return useMutation(updateTaskTemplateMutationOptions())
}

export function useDeleteTaskTemplateMutation() {
	return useMutation(deleteTaskTemplateMutationOptions())
}

export function useCreateTaskFromTemplateMutation() {
	return useMutation(createTaskFromTemplateMutationOptions())
}
