<template>
	<div class="templates-page container is-max-widescreen">
		<div class="page-header">
			<div>
				<h1 class="title">
					{{ $t('templates.title') }}
				</h1>
				<p class="subtitle">
					{{ $t('templates.project.captureText') }}
				</p>
			</div>
			<div class="tabs is-boxed">
				<ul>
					<li :class="{'is-active': tab === 'project'}">
						<button
							type="button"
							@click="tab = 'project'"
						>
							{{ $t('templates.tabs.projects') }}
						</button>
					</li>
					<li :class="{'is-active': tab === 'task'}">
						<button
							type="button"
							@click="tab = 'task'"
						>
							{{ $t('templates.tabs.tasks') }}
						</button>
					</li>
				</ul>
			</div>
		</div>

		<section
			v-if="tab === 'project'"
			class="templates-layout"
		>
			<div class="template-list">
				<div class="list-toolbar">
					<XButton
						icon="plus"
						@click="startCreateProjectTemplate"
					>
						{{ $t('templates.project.create') }}
					</XButton>
					<RouterLink
						class="button is-light"
						:to="{name: 'projects.index'}"
					>
						<Icon icon="layer-group" />
						<span>{{ $t('templates.project.captureTitle') }}</span>
					</RouterLink>
				</div>

				<p
					v-if="projectLoading"
					class="has-text-grey"
				>
					{{ $t('misc.loading') }}
				</p>
				<p
					v-else-if="projectTemplates.length === 0"
					class="empty-state"
				>
					{{ $t('templates.project.empty') }}
				</p>

				<article
					v-for="template in projectTemplates"
					:key="template.id"
					class="card template-card"
				>
					<div class="card-content">
						<div class="template-card-header">
							<h2 class="title is-5">
								{{ template.title }}
							</h2>
							<span class="template-owner">
								{{ template.created_by?.username ?? `#${template.id}` }}
							</span>
						</div>
						<p class="template-description">
							{{ template.description || template.snapshot.project?.description }}
						</p>
						<div class="template-meta">
							<span class="tag is-light">{{ $t('templates.project.views', {count: template.snapshot.views?.length ?? 0}) }}</span>
							<span class="tag is-light">{{ $t('templates.project.labels', {count: template.snapshot.labels?.length ?? 0}) }}</span>
							<span class="tag is-light">{{ $t('templates.project.fields', {count: template.snapshot.fields?.length ?? 0}) }}</span>
						</div>
						<div class="template-actions">
							<RouterLink
								class="button is-primary is-small"
								:to="{name: 'project.create', query: {templateId: template.id}}"
							>
								<Icon icon="plus" />
								<span>{{ $t('templates.project.use') }}</span>
							</RouterLink>
							<XButton
								class="is-small"
								icon="pen"
								@click="startEditProjectTemplate(template)"
							>
								{{ $t('menu.edit') }}
							</XButton>
							<XButton
								class="is-small"
								icon="trash-alt"
								danger
								:aria-label="$t('templates.project.delete')"
								@click="askDeleteProjectTemplate(template)"
							/>
						</div>
					</div>
				</article>
			</div>

			<aside
				v-if="projectFormOpen"
				class="template-editor card"
			>
				<div class="card-content">
					<h2 class="title is-5">
						{{ projectForm.id ? $t('templates.project.edit') : $t('templates.project.create') }}
					</h2>
					<form @submit.prevent="saveProjectTemplate">
						<FormField
							v-model="projectForm.title"
							:label="$t('templates.project.name')"
							:disabled="projectSavePending"
							required
						/>
						<FormField :label="$t('templates.project.description')">
							<textarea
								v-model="projectForm.description"
								class="textarea"
								:disabled="projectSavePending"
								rows="4"
							/>
						</FormField>
						<div class="form-actions">
							<XButton
								type="submit"
								variant="primary"
								:loading="projectSavePending"
							>
								{{ projectForm.id ? $t('templates.project.saveChanges') : $t('templates.project.save') }}
							</XButton>
							<XButton
								:disabled="projectSavePending"
								@click="closeProjectForm"
							>
								{{ $t('misc.cancel') }}
							</XButton>
						</div>
					</form>
				</div>
			</aside>
		</section>

		<section
			v-else
			class="templates-layout"
		>
			<div class="template-list">
				<div class="list-toolbar">
					<XButton
						icon="plus"
						@click="startCreateTaskTemplate"
					>
						{{ $t('templates.task.create') }}
					</XButton>
				</div>

				<p
					v-if="taskLoading"
					class="has-text-grey"
				>
					{{ $t('misc.loading') }}
				</p>
				<p
					v-else-if="taskTemplates.length === 0"
					class="empty-state"
				>
					{{ $t('templates.task.empty') }}
				</p>

				<article
					v-for="template in taskTemplates"
					:key="template.id"
					class="card template-card"
				>
					<div class="card-content">
						<div class="template-card-header">
							<h2 class="title is-5">
								{{ template.title }}
							</h2>
							<span class="template-owner">{{ template.created_by?.username ?? `#${template.id}` }}</span>
						</div>
						<p class="template-description">
							{{ template.description }}
						</p>
						<div class="template-meta">
							<span
								v-for="label in (template.labels ?? [])"
								:key="label.title"
								class="tag is-info is-light"
							>
								{{ label.title }}
							</span>
						</div>
						<div class="template-actions">
							<XButton
								class="is-small"
								icon="paper-plane"
								@click="startCreateTaskFromTemplate(template)"
							>
								{{ $t('templates.task.use') }}
							</XButton>
							<XButton
								class="is-small"
								icon="pen"
								@click="startEditTaskTemplate(template)"
							>
								{{ $t('menu.edit') }}
							</XButton>
							<XButton
								class="is-small"
								icon="trash-alt"
								danger
								:aria-label="$t('templates.task.delete')"
								@click="askDeleteTaskTemplate(template)"
							/>
						</div>
					</div>
				</article>
			</div>

			<aside
				v-if="taskFormOpen || taskTargetOpen"
				class="template-editor card"
			>
				<div class="card-content">
					<template v-if="taskFormOpen">
						<h2 class="title is-5">
							{{ taskForm.id ? $t('templates.task.edit') : $t('templates.task.create') }}
						</h2>
						<form @submit.prevent="saveTaskTemplate">
							<FormField
								v-model="taskForm.title"
								:label="$t('templates.task.name')"
								:disabled="taskSavePending"
								required
							/>
							<FormField :label="$t('templates.task.description')">
								<textarea
									v-model="taskForm.description"
									class="textarea"
									:disabled="taskSavePending"
									rows="4"
								/>
							</FormField>
							<FormField :label="$t('templates.task.labels')">
								<input
									v-model="taskForm.labelsText"
									class="input"
									:disabled="taskSavePending"
									placeholder="bug, urgent"
								>
							</FormField>
							<div class="form-actions">
								<XButton
									type="submit"
									variant="primary"
									:loading="taskSavePending"
								>
									{{ taskForm.id ? $t('templates.task.saveChanges') : $t('templates.task.save') }}
								</XButton>
								<XButton
									:disabled="taskSavePending"
									@click="closeTaskForm"
								>
									{{ $t('misc.cancel') }}
								</XButton>
							</div>
						</form>
					</template>

					<template v-else-if="taskTargetTemplate">
						<h2 class="title is-5">
							{{ $t('templates.task.createTask') }}
						</h2>
						<p class="template-description">
							{{ taskTargetTemplate.title }}
						</p>
						<FormField :label="$t('templates.task.targetProject')">
							<ProjectSearch v-model="targetProject" />
						</FormField>
						<div class="form-actions">
							<XButton
								variant="primary"
								icon="paper-plane"
								:disabled="!targetProject || taskCreatePending"
								:loading="taskCreatePending"
								@click="createTaskFromTemplate"
							>
								{{ $t('templates.task.createTask') }}
							</XButton>
							<XButton @click="closeTaskTarget">
								{{ $t('misc.cancel') }}
							</XButton>
						</div>
					</template>
				</div>
			</aside>
		</section>

		<Modal
			:enabled="deleteModalOpen"
			@close="closeDeleteModal"
			@submit="confirmDelete"
		>
			<template #header>
				<span>{{ deleteTitle }}</span>
			</template>
			<template #text>
				<p>{{ deleteMessage }}</p>
			</template>
		</Modal>
	</div>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useRouter} from 'vue-router'
import {useI18n} from 'vue-i18n'

import FormField from '@/components/input/FormField.vue'
import Modal from '@/components/misc/Modal.vue'
import ProjectSearch from '@/components/tasks/partials/ProjectSearch.vue'
import XButton from '@/components/input/Button.vue'

import {useTitle} from '@/composables/useTitle'
import {useProjectTemplates} from '@/composables/useProjectTemplates'
import {useTaskTemplates} from '@/composables/useTaskTemplates'
import type {ProjectResponse} from '@/client/queries/projects'
import {
	useCreateProjectTemplateMutation,
	useDeleteProjectTemplateMutation,
	useUpdateProjectTemplateMutation,
	type ProjectTemplateResponse,
} from '@/client/queries/projectTemplates'
import {
	useCreateTaskFromTemplateMutation,
	useCreateTaskTemplateMutation,
	useDeleteTaskTemplateMutation,
	useUpdateTaskTemplateMutation,
	type TaskTemplateResponse,
} from '@/client/queries/taskTemplates'

type TemplateTab = 'project' | 'task'
type DeleteTarget =
	| {kind: 'project'; template: ProjectTemplateResponse}
	| {kind: 'task'; template: TaskTemplateResponse}
	| null

const {t} = useI18n({useScope: 'global'})
const router = useRouter()
useTitle(() => t('templates.title'))

const tab = ref<TemplateTab>('project')
const {templates: projectTemplates, isLoading: projectLoading} = useProjectTemplates()
const {templates: taskTemplates, isLoading: taskLoading} = useTaskTemplates()

const createProjectMutation = useCreateProjectTemplateMutation()
const updateProjectMutation = useUpdateProjectTemplateMutation()
const deleteProjectMutation = useDeleteProjectTemplateMutation()
const createTaskMutation = useCreateTaskTemplateMutation()
const updateTaskMutation = useUpdateTaskTemplateMutation()
const deleteTaskMutation = useDeleteTaskTemplateMutation()
const createTaskFromTemplateMutation = useCreateTaskFromTemplateMutation()

const projectFormOpen = ref(false)
const projectForm = ref({id: 0, title: '', description: ''})
const projectSavePending = computed(() =>
	createProjectMutation.isPending.value || updateProjectMutation.isPending.value,
)

const taskFormOpen = ref(false)
const taskForm = ref({id: 0, title: '', description: '', labelsText: ''})
const taskSavePending = computed(() =>
	createTaskMutation.isPending.value || updateTaskMutation.isPending.value,
)

const taskTargetOpen = ref(false)
const taskTargetTemplate = ref<TaskTemplateResponse | null>(null)
const targetProject = ref<ProjectResponse | null>(null)
const taskCreatePending = computed(() => createTaskFromTemplateMutation.isPending.value)

const deleteModalOpen = ref(false)
const deleteTarget = ref<DeleteTarget>(null)

const deleteTitle = computed(() =>
	deleteTarget.value?.kind === 'task'
		? t('templates.task.delete')
		: t('templates.project.delete'),
)
const deleteMessage = computed(() =>
	deleteTarget.value?.kind === 'task'
		? t('templates.task.deleteConfirm')
		: t('templates.project.deleteConfirm'),
)

function startCreateProjectTemplate() {
	projectForm.value = {id: 0, title: '', description: ''}
	projectFormOpen.value = true
}

function startEditProjectTemplate(template: ProjectTemplateResponse) {
	projectForm.value = {
		id: template.id,
		title: template.title,
		description: template.description ?? '',
	}
	projectFormOpen.value = true
}

function closeProjectForm() {
	projectFormOpen.value = false
}

async function saveProjectTemplate() {
	if (!projectForm.value.title.trim() || projectSavePending.value) {
		return
	}
	const form = projectForm.value
	if (form.id) {
		const existing = projectTemplates.value.find(template => template.id === form.id)
		await updateProjectMutation.mutateAsync({
			id: form.id,
			title: form.title.trim(),
			description: form.description,
			snapshot: existing?.snapshot,
		})
	} else {
		await createProjectMutation.mutateAsync({
			title: form.title.trim(),
			description: form.description,
			snapshot: {
				version: 1,
				project: {title: form.title.trim(), description: form.description},
				views: [],
				labels: [],
				fields: [],
			},
		})
	}
	closeProjectForm()
}

function startCreateTaskTemplate() {
	taskForm.value = {id: 0, title: '', description: '', labelsText: ''}
	taskFormOpen.value = true
	taskTargetOpen.value = false
}

function startEditTaskTemplate(template: TaskTemplateResponse) {
	taskForm.value = {
		id: template.id,
		title: template.title,
		description: template.description ?? '',
		labelsText: (template.labels ?? []).map(label => label.title).join(', '),
	}
	taskFormOpen.value = true
	taskTargetOpen.value = false
}

function closeTaskForm() {
	taskFormOpen.value = false
}

function labelsFromText(text: string) {
	return [...new Set(
		text.split(/[,\n]/).map(label => label.trim()).filter(Boolean),
	)].map(title => ({title}))
}

async function saveTaskTemplate() {
	if (!taskForm.value.title.trim() || taskSavePending.value) {
		return
	}
	const form = taskForm.value
	const labels = labelsFromText(form.labelsText)
	if (form.id) {
		await updateTaskMutation.mutateAsync({
			id: form.id,
			title: form.title.trim(),
			description: form.description,
			labels,
		})
	} else {
		await createTaskMutation.mutateAsync({
			title: form.title.trim(),
			description: form.description,
			labels,
		})
	}
	closeTaskForm()
}

function startCreateTaskFromTemplate(template: TaskTemplateResponse) {
	taskTargetTemplate.value = template
	targetProject.value = null
	taskTargetOpen.value = true
	taskFormOpen.value = false
}

function closeTaskTarget() {
	taskTargetOpen.value = false
	taskTargetTemplate.value = null
	targetProject.value = null
}

async function createTaskFromTemplate() {
	if (!taskTargetTemplate.value || !targetProject.value || taskCreatePending.value) {
		return
	}
	const task = await createTaskFromTemplateMutation.mutateAsync({
		templateId: taskTargetTemplate.value.id,
		projectId: targetProject.value.id,
	})
	closeTaskTarget()
	if (typeof task.id === 'number') {
		await router.push({name: 'task.detail', params: {id: task.id}})
	}
}

function askDeleteProjectTemplate(template: ProjectTemplateResponse) {
	deleteTarget.value = {kind: 'project', template}
	deleteModalOpen.value = true
}

function askDeleteTaskTemplate(template: TaskTemplateResponse) {
	deleteTarget.value = {kind: 'task', template}
	deleteModalOpen.value = true
}

function closeDeleteModal() {
	deleteModalOpen.value = false
	deleteTarget.value = null
}

async function confirmDelete() {
	const target = deleteTarget.value
	if (!target) {
		closeDeleteModal()
		return
	}
	if (target.kind === 'project') {
		await deleteProjectMutation.mutateAsync({id: target.template.id})
	} else {
		await deleteTaskMutation.mutateAsync({id: target.template.id})
	}
	closeDeleteModal()
}
</script>

<style scoped lang="scss">
.templates-page {
	padding-block: 2rem;
}

.page-header {
	display: flex;
	align-items: flex-start;
	justify-content: space-between;
	gap: 1rem;
	margin-block-end: 1.5rem;
	flex-wrap: wrap;
}

.templates-layout {
	display: grid;
	grid-template-columns: minmax(0, 1fr) 22rem;
	gap: 1.5rem;
	align-items: start;
}

.list-toolbar {
	display: flex;
	gap: 0.75rem;
	margin-block-end: 1rem;
	flex-wrap: wrap;
}

.empty-state {
	padding: 2rem;
	text-align: center;
	color: var(--grey-500);
	border: 1px dashed var(--grey-300);
	border-radius: 0.75rem;
}

.template-card {
	margin-block-end: 1rem;
}

.template-card-header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: 1rem;
}

.template-owner {
	color: var(--grey-500);
	font-size: 0.8rem;
	white-space: nowrap;
}

.template-description {
	white-space: pre-wrap;
	color: var(--text-light);
}

.template-meta {
	display: flex;
	flex-wrap: wrap;
	gap: 0.5rem;
	margin-block: 0.75rem;
}

.template-actions {
	display: flex;
	flex-wrap: wrap;
	gap: 0.5rem;
	align-items: center;
}

.template-editor {
	position: sticky;
	inset-block-start: 1rem;
}

.form-actions {
	display: flex;
	gap: 0.75rem;
	margin-block-start: 1rem;
	flex-wrap: wrap;
}

@media (width <= 1024px) {
	.templates-layout {
		grid-template-columns: 1fr;
	}

	.template-editor {
		position: static;
	}
}
</style>
