import {useMutation} from '@tanstack/vue-query'

import {
	projectTemplatesCreate,
	projectTemplatesDelete,
	projectTemplatesInstantiate,
	projectTemplatesList,
	projectTemplatesUpdate,
	projectsCreateTemplate,
} from '@/client/generated'
import type {
	ProjectTemplate,
	ProjectTemplateSnapshot,
	ProjectTemplateWritable,
} from '@/client/generated'
import {queryClient} from '@/client/queryClient'
import {i18n} from '@/i18n'

import {contextMutationOptions} from './contextMutation'
import {fetchAllPages} from './fetchAllPages'
import {labelKeys} from './labels'
import {normalizeProject, projectKeys, type ProjectResponse} from './projects'

export type ProjectTemplateResponse = ProjectTemplate & Required<Pick<ProjectTemplate, 'id' | 'title' | 'snapshot'>>

export type CreateProjectTemplateInput = ProjectTemplateWritable
export type UpdateProjectTemplateInput = Required<Pick<ProjectTemplate, 'id'>> & ProjectTemplateWritable
export type CaptureProjectTemplateInput = {
	projectId: number
	title?: string
	description?: string
}
export type InstantiateProjectTemplateInput = {
	templateId: number
	title?: string
	description?: string
	hex_color?: string
	parent_project_id?: number
}

export const projectTemplateKeys = {
	all: ['project-templates'] as const,
	list: () => [...projectTemplateKeys.all, 'list'] as const,
	detail: (id: number) => [...projectTemplateKeys.all, 'detail', id] as const,
}

export function createEmptyProjectTemplateSnapshot(title = ''): ProjectTemplateSnapshot {
	return {
		version: 1,
		project: {title},
		views: [],
		labels: [],
		fields: [],
	}
}

export function normalizeProjectTemplate(template: ProjectTemplate): ProjectTemplateResponse {
	if (typeof template.id !== 'number') {
		throw new Error('Project template response is missing an id')
	}
	return {
		...template,
		id: template.id,
		title: template.title ?? '',
		snapshot: template.snapshot ?? createEmptyProjectTemplateSnapshot(template.title ?? ''),
	}
}

async function fetchAllProjectTemplates(): Promise<ProjectTemplateResponse[]> {
	const templates = await fetchAllPages<ProjectTemplate>(async page =>
		(await projectTemplatesList({query: {page}})).data,
	)
	return templates.map(normalizeProjectTemplate)
}

export function projectTemplatesQuery() {
	return {
		queryKey: projectTemplateKeys.list(),
		queryFn: fetchAllProjectTemplates,
		staleTime: 60 * 1000,
	}
}

export function ensureProjectTemplates(): Promise<ProjectTemplateResponse[]> {
	return queryClient.ensureQueryData(projectTemplatesQuery())
}

export function refreshProjectTemplates(): Promise<ProjectTemplateResponse[]> {
	return queryClient.fetchQuery({...projectTemplatesQuery(), staleTime: 0})
}

export function getProjectTemplateById(templates: readonly ProjectTemplateResponse[], id: number): ProjectTemplateResponse | undefined {
	return templates.find(template => template.id === id)
}

export function createProjectTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async (input: CreateProjectTemplateInput) => {
			const {data} = await projectTemplatesCreate({body: input})
			return normalizeProjectTemplate(data)
		},
		onSuccess: (created, _input, client) => {
			client.setQueryData<ProjectTemplateResponse[]>(projectTemplateKeys.list(), current =>
				current
					? [...current.filter(template => template.id !== created.id), created]
					: [created],
			)
		},
		onSettled: (_input, client) =>
			client.invalidateQueries({queryKey: projectTemplateKeys.list()}),
		successMessage: () => i18n.global.t('templates.project.createSuccess'),
	})
}

export function captureProjectTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({projectId, ...body}: CaptureProjectTemplateInput) => {
			const {data} = await projectsCreateTemplate({
				path: {project: projectId},
				body,
			})
			if (!data.template) {
				throw new Error('Project template capture response is missing the template')
			}
			return normalizeProjectTemplate(data.template)
		},
		onSuccess: (created, _input, client) => {
			client.setQueryData<ProjectTemplateResponse[]>(projectTemplateKeys.list(), current =>
				current
					? [...current.filter(template => template.id !== created.id), created]
					: [created],
			)
		},
		onSettled: (_input, client) =>
			client.invalidateQueries({queryKey: projectTemplateKeys.list()}),
		successMessage: () => i18n.global.t('templates.project.captureSuccess'),
	})
}

export function updateProjectTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({id, ...body}: UpdateProjectTemplateInput) => {
			const {data} = await projectTemplatesUpdate({path: {id}, body})
			return normalizeProjectTemplate(data)
		},
		onSuccess: (updated, _input, client) => {
			client.setQueryData<ProjectTemplateResponse[]>(projectTemplateKeys.list(), current =>
				current?.map(template => template.id === updated.id ? updated : template),
			)
			client.setQueryData(projectTemplateKeys.detail(updated.id), updated)
		},
		onSettled: ({id}, client) => Promise.all([
			client.invalidateQueries({queryKey: projectTemplateKeys.list()}),
			client.invalidateQueries({queryKey: projectTemplateKeys.detail(id)}),
		]),
		successMessage: () => i18n.global.t('templates.project.updateSuccess'),
	})
}

export function deleteProjectTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({id}: Pick<ProjectTemplate, 'id'> & {id: number}) => {
			await projectTemplatesDelete({path: {id}})
			return id
		},
		onSuccess: (id, _input, client) => {
			client.setQueryData<ProjectTemplateResponse[]>(projectTemplateKeys.list(), current =>
				current?.filter(template => template.id !== id),
			)
			client.removeQueries({queryKey: projectTemplateKeys.detail(id)})
		},
		onSettled: (_input, client) =>
			client.invalidateQueries({queryKey: projectTemplateKeys.list()}),
		successMessage: () => i18n.global.t('templates.project.deleteSuccess'),
	})
}

export function instantiateProjectTemplateMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({templateId, ...body}: InstantiateProjectTemplateInput) => {
			const {data} = await projectTemplatesInstantiate({
				path: {id: templateId},
				body,
			})
			if (!data.project) {
				throw new Error('Project template instantiation response is missing the project')
			}
			return normalizeProject(data.project) as ProjectResponse
		},
		onSuccess: (project, _input, client) => {
			client.setQueryData(projectKeys.detail(project.id), project)
		},
		onSettled: (_input, client) => Promise.all([
			client.invalidateQueries({queryKey: projectKeys.list(), refetchType: 'none'}),
			client.invalidateQueries({queryKey: labelKeys.all}),
		]),
		successMessage: () => i18n.global.t('templates.project.instantiateSuccess'),
	})
}

export function useCreateProjectTemplateMutation() {
	return useMutation(createProjectTemplateMutationOptions())
}

export function useCaptureProjectTemplateMutation() {
	return useMutation(captureProjectTemplateMutationOptions())
}

export function useUpdateProjectTemplateMutation() {
	return useMutation(updateProjectTemplateMutationOptions())
}

export function useDeleteProjectTemplateMutation() {
	return useMutation(deleteProjectTemplateMutationOptions())
}

export function useInstantiateProjectTemplateMutation() {
	return useMutation(instantiateProjectTemplateMutationOptions())
}
