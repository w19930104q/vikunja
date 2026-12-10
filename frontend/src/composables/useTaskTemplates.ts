import {computed} from 'vue'
import {useQuery} from '@tanstack/vue-query'

import {taskTemplatesQuery, type TaskTemplateResponse} from '@/client/queries/taskTemplates'
import {queryClient} from '@/client/queryClient'

export function useTaskTemplates() {
	const query = useQuery(taskTemplatesQuery(), queryClient)
	const templates = computed<TaskTemplateResponse[]>(() => query.data.value ?? [])

	return {
		query,
		templates,
		isLoading: computed(() => query.isPending.value),
	}
}
