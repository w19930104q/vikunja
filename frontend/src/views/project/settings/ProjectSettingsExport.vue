<template>
	<Modal
		:aria-label="t('project.export.title')"
		@close="goBack()"
		@submit="exportArchive()"
	>
		<template #header>
			<span>{{ t('project.export.title', {project: project.title}) }}</span>
		</template>

		<template #text>
			<div class="export-form">
				<p class="export-form__intro">
					{{ t('project.export.description') }}
				</p>
				<p class="export-form__fields">
					<Icon icon="list-check" />
					{{ t('project.export.fields') }}
				</p>

				<FormField :label="t('project.export.format')">
					<template #default="{id}">
						<FormSelect
							:id="id"
							v-model="format"
							:options="formatOptions"
						/>
					</template>
				</FormField>

				<FormField :label="t('project.export.descriptionFormat')">
					<template #default="{id}">
						<FormSelect
							:id="id"
							v-model="descriptionFormat"
							:options="descriptionFormatOptions"
						/>
					</template>
				</FormField>

				<div class="export-form__dates">
					<FormField
						id="task-export-created-from"
						v-model="createdFrom"
						type="date"
						:label="t('project.export.createdFrom')"
						:max="createdTo || undefined"
					/>
					<FormField
						id="task-export-created-to"
						v-model="createdTo"
						type="date"
						:label="t('project.export.createdTo')"
						:min="createdFrom || undefined"
					/>
				</div>
				<p
					v-if="rangeInvalid"
					class="help is-danger"
					role="alert"
				>
					{{ t('project.export.rangeInvalid') }}
				</p>

				<p class="export-form__consistency">
					<Icon icon="lock" />
					{{ t('project.export.consistency') }}
				</p>
			</div>
		</template>

		<template #actions>
			<XButton
				variant="tertiary"
				@click="goBack()"
			>
				{{ t('misc.cancel') }}
			</XButton>
			<XButton
				variant="primary"
				icon="download"
				:loading="downloading"
				:disabled="rangeInvalid"
				@click="exportArchive()"
			>
				{{ t('project.export.download') }}
			</XButton>
		</template>
	</Modal>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useI18n} from 'vue-i18n'

import Modal from '@/components/misc/Modal.vue'
import FormField from '@/components/input/FormField.vue'
import FormSelect from '@/components/input/FormSelect.vue'
import Icon from '@/components/misc/Icon'

import {downloadTaskExport, type TaskExportDescriptionFormat, type TaskExportFormat} from '@/client/queries/taskExport'
import {useGoBack} from '@/composables/useGoBack'
import {useProject} from '@/composables/useProject'
import {useTitle} from '@/composables/useTitle'
import {error, success} from '@/message'

const props = defineProps<{
	projectId: number
}>()

defineOptions({name: 'ProjectSettingsExport'})

const {t} = useI18n({useScope: 'global'})
const goBack = useGoBack()
const {project} = useProject(() => props.projectId)
useTitle(() => t('project.export.title', {project: project.value.title}))

const format = ref<TaskExportFormat>('csv')
const descriptionFormat = ref<TaskExportDescriptionFormat>('html')
const createdFrom = ref('')
const createdTo = ref('')
const downloading = ref(false)

const formatOptions = computed(() => [
	{value: 'csv' satisfies TaskExportFormat, label: t('project.export.csv')},
	{value: 'json' satisfies TaskExportFormat, label: t('project.export.json')},
])

const descriptionFormatOptions = computed(() => [
	{value: 'html' satisfies TaskExportDescriptionFormat, label: t('project.export.descriptionHtml')},
	{value: 'markdown' satisfies TaskExportDescriptionFormat, label: t('project.export.descriptionMarkdown')},
])

const rangeInvalid = computed(() =>
	Boolean(createdFrom.value && createdTo.value && createdFrom.value > createdTo.value),
)

async function exportArchive() {
	if (downloading.value || rangeInvalid.value) {
		return
	}

	downloading.value = true
	try {
		const filename = await downloadTaskExport({
			projectId: props.projectId,
			format: format.value,
			descriptionFormat: descriptionFormat.value,
			createdFrom: createdFrom.value || undefined,
			createdTo: createdTo.value || undefined,
		})
		success({message: t('project.export.success', {filename})})
		goBack()
	} catch (cause) {
		error(cause)
	} finally {
		downloading.value = false
	}
}
</script>

<style lang="scss" scoped>
.export-form {
	display: flex;
	flex-direction: column;
	gap: 1rem;

	&__intro,
	&__fields,
	&__consistency {
		margin: 0;
		color: var(--text);
		line-height: 1.6;
	}

	&__fields,
	&__consistency {
		display: flex;
		align-items: flex-start;
		gap: .5rem;
		color: var(--grey-600);
		font-size: .9rem;
	}

	&__dates {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: 1rem;
	}

	&__consistency .icon {
		margin-block-start: .2rem;
		color: var(--primary);
		flex: none;
	}
}

@media (max-width: $mobile) {
	.export-form__dates {
		grid-template-columns: 1fr;
	}
}
</style>
