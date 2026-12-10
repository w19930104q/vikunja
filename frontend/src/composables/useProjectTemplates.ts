import {computed} from 'vue'
import {useQuery} from '@tanstack/vue-query'

import {projectTemplatesQuery, type ProjectTemplateResponse} from '@/client/queries/projectTemplates'
import {queryClient} from '@/client/queryClient'

export function useProjectTemplates() {
	const query = useQuery(projectTemplatesQuery(), queryClient)
	const templates = computed<ProjectTemplateResponse[]>(() => query.data.value ?? [])

	return {
		query,
		templates,
		isLoading: computed(() => query.isPending.value),
	}
}
