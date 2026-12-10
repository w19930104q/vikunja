<template>
	<CreateEdit
		v-model:loading="isSubmitting"
		:title="$t('templates.project.captureTitle')"
		primary-icon="copy"
		:primary-label="$t('templates.project.captureButton')"
		@primary="captureTemplate"
	>
		<p>{{ $t('templates.project.captureText') }}</p>
		<FormField :label="$t('templates.project.name')">
			<input
				v-model="templateName"
				class="input"
				:disabled="isSubmitting"
				:placeholder="`${project.title} ${$t('templates.project.defaultNameSuffix')}`"
				type="text"
				name="projectTemplateName"
			>
		</FormField>
		<FormField :label="$t('templates.project.description')">
			<textarea
				v-model="templateDescription"
				class="textarea"
				:disabled="isSubmitting"
				rows="4"
			/>
		</FormField>
	</CreateEdit>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {useI18n} from 'vue-i18n'

import CreateEdit from '@/components/misc/CreateEdit.vue'
import FormField from '@/components/input/FormField.vue'

import {useTitle} from '@/composables/useTitle'
import {useProject} from '@/composables/useProject'
import {useCaptureProjectTemplateMutation} from '@/client/queries/projectTemplates'

const {t} = useI18n({useScope: 'global'})
const route = useRoute()
const router = useRouter()
const projectId = Number(route.params.projectId)
const {project} = useProject(() => projectId)
const captureMutation = useCaptureProjectTemplateMutation()

useTitle(() => t('templates.project.captureTitle'))

const templateName = ref('')
const templateDescription = ref('')
const isSubmitting = ref(false)

async function captureTemplate() {
	if (isSubmitting.value) {
		return
	}
	isSubmitting.value = true
	try {
		await captureMutation.mutateAsync({
			projectId,
			title: templateName.value.trim() || undefined,
			description: templateDescription.value.trim(),
		})
		await router.push({name: 'templates.index'})
	} finally {
		isSubmitting.value = false
	}
}
</script>
