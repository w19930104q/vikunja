<template>
	<CreateEdit
		v-model:loading="isSubmitting"
		:title="$t('project.create.header')"
		:primary-disabled="project.title === ''"
		@create="createProject()"
	>
		<FormField :label="$t('templates.project.select')">
			<FormSelect
				v-model="selectedTemplateId"
				:options="templateOptions"
				:loading="templatesLoading"
				model-modifiers.number
			/>
		</FormField>
		<p class="help">
			<RouterLink :to="{name: 'templates.index'}">
				{{ $t('templates.project.manage') }}
			</RouterLink>
		</p>
		<FormField
			v-model="project.title"
			v-focus
			:label="$t('project.title')"
			:disabled="isSubmitting"
			:loading="isSubmitting"
			:placeholder="$t('project.create.titlePlaceholder')"
			type="text"
			name="projectTitle"
			:error="showError && project.title === '' ? $t('project.create.addTitleRequired') : null"
			@keyup.enter="createProject()"
			@keyup.esc="goBack()"
		/>
		<FormField
			v-if="projectList.hasProjects"
			:label="$t('project.parent')"
		>
			<ProjectSearch v-model="parentProject" />
		</FormField>
		<FormField :label="$t('project.color')">
			<ColorPicker v-model="project.hex_color" />
		</FormField>
	</CreateEdit>
</template>

<script setup lang="ts">
import {computed, ref, reactive, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute, useRouter} from 'vue-router'

import CreateEdit from '@/components/misc/CreateEdit.vue'
import ColorPicker from '@/components/input/ColorPicker.vue'
import FormField from '@/components/input/FormField.vue'
import FormSelect from '@/components/input/FormSelect.vue'

import {useTitle} from '@/composables/useTitle'
import {useProjects} from '@/composables/useProjects'
import {useProjectTemplates} from '@/composables/useProjectTemplates'
import {useGoBack} from '@/composables/useGoBack'
import ProjectSearch from '@/components/tasks/partials/ProjectSearch.vue'
import {
	createProjectDraft,
	useCreateProjectMutation,
	type ProjectResponse,
} from '@/client/queries/projects'
import {useInstantiateProjectTemplateMutation} from '@/client/queries/projectTemplates'

const props = defineProps<{
	parentProjectId?: number,
}>()

const {t} = useI18n({useScope: 'global'})
const router = useRouter()
const route = useRoute()
const goBack = useGoBack()
const createMutation = useCreateProjectMutation()
const instantiateTemplateMutation = useInstantiateProjectTemplateMutation()
const {templates: projectTemplates, isLoading: templatesLoading} = useProjectTemplates()

useTitle(() => t('project.create.header'))

const showError = ref(false)
const project = reactive(createProjectDraft())
const projectList = useProjects()
const parentProject = ref<ProjectResponse | null>(null)
const isSubmitting = ref(false)
const initialTemplateId = typeof route.query.templateId === 'string'
	? Number(route.query.templateId)
	: 0
const selectedTemplateId = ref(Number.isInteger(initialTemplateId) && initialTemplateId > 0 ? initialTemplateId : 0)

const templateOptions = computed(() => [
	{value: 0, label: t('templates.project.blank')},
	...projectTemplates.value.map(template => ({
		value: template.id,
		label: template.title,
	})),
])

const selectedTemplate = computed(() =>
	projectTemplates.value.find(template => template.id === selectedTemplateId.value) ?? null,
)

watch(selectedTemplate, template => {
	if (!template) {
		return
	}
	const snapshotProject = template.snapshot.project
	project.title = snapshotProject?.title || template.title
	project.hex_color = snapshotProject?.hex_color
		? `#${snapshotProject.hex_color}`
		: ''
})

watch(
	() => props.parentProjectId,
	() => parentProject.value = projectList.projects[props.parentProjectId ?? 0],
	{immediate: true},
)

async function createProject() {
	if (project.title === '') {
		showError.value = true
		return
	}
	showError.value = false

	if (isSubmitting.value) {
		return
	}

	isSubmitting.value = true

	if (parentProject.value) {
		project.parent_project_id = parentProject.value.id
	}

	try {
		let created: ProjectResponse
		if (selectedTemplate.value) {
			created = await instantiateTemplateMutation.mutateAsync({
				templateId: selectedTemplate.value.id,
				title: project.title,
				description: project.description || undefined,
				hex_color: project.hex_color || undefined,
				parent_project_id: parentProject.value?.id ?? 0,
			})
		} else {
			created = await createMutation.mutateAsync(project)
		}
		await router.push({name: 'project.index', params: {projectId: created.id}})
	} finally {
		isSubmitting.value = false
	}
}
</script>

<style scoped lang="scss">
.help {
	margin-block-start: -0.5rem;
	margin-block-end: 1rem;
}
</style>
