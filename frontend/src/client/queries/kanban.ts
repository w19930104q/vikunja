import {queryOptions, type QueryKey} from '@tanstack/vue-query'
import {bucketsList, projectViewBucketsTasksList, type Bucket} from '@/client/generated'
import {normalizeTask, type TaskFilterParams, type TaskResponse} from './tasks'

export const TASKS_PER_BUCKET = 25
export const BUCKET_TASK_PARAMS = {
	per_page: TASKS_PER_BUCKET,
	expand: ['comment_count', 'is_unread'],
} satisfies TaskFilterParams

export type BucketResponse = Omit<Bucket,
	'id' |
	'title' |
	'count' |
	'limit' |
	'position' |
	'tasks'
> & {
	id: number
	title: string
	count: number
	limit: number
	position: number
	wip_limit: number
	wip_count: number
	wip_exempt_task_ids: number[]
	tasks: TaskResponse[]
}

export type BoardData = {buckets: BucketResponse[]}

export function normalizeBucket(bucket: Bucket): BucketResponse {
	if (typeof bucket.id !== 'number') {
		throw new Error('Bucket response is missing an id')
	}

	return {
		...bucket,
		id: bucket.id,
		title: bucket.title ?? '',
		count: bucket.count ?? 0,
		limit: bucket.limit ?? 0,
		position: bucket.position ?? 0,
		wip_limit: bucket.wip_limit ?? 0,
		wip_count: bucket.wip_count ?? 0,
		wip_exempt_task_ids: bucket.wip_exempt_task_ids ?? [],
		tasks: (bucket.tasks ?? []).map(normalizeTask),
	}
}

export function isBucketWIPFull(bucket: BucketResponse): boolean {
	return bucket.wip_limit > 0 && bucket.wip_count >= bucket.wip_limit
}

export function isBucketAtCapacity(bucket: BucketResponse): boolean {
	return (bucket.limit > 0 && bucket.count >= bucket.limit) || isBucketWIPFull(bucket)
}

export function withBucketWIPExemption(
	board: BoardData,
	bucketId: number,
	taskId: number,
	exempt: boolean,
	taskDone: boolean,
): BoardData {
	return {
		...board,
		buckets: board.buckets.map(bucket => {
			if (bucket.id !== bucketId) return bucket

			const exemptTaskIDs = new Set(bucket.wip_exempt_task_ids)
			if (exempt) exemptTaskIDs.add(taskId)
			else exemptTaskIDs.delete(taskId)

			let wipCount = bucket.wip_count
			if (!taskDone) {
				wipCount = Math.max(0, wipCount + (exempt ? -1 : 1))
			}

			return {
				...bucket,
				wip_count: wipCount,
				wip_exempt_task_ids: [...exemptTaskIDs],
			}
		}),
	}
}

export function bucketHasMore(bucket: BucketResponse): boolean {
	return bucket.tasks.length < bucket.count
}

// Derived from the loaded tasks: moving tasks out of a bucket shifts the server's page offsets.
export function nextBucketPage(bucket: BucketResponse): number {
	return Math.floor(bucket.tasks.length / TASKS_PER_BUCKET) + 1
}

export const kanbanKeys = {
	all: ['kanban'] as const,
	view: (project: number, view: number) => [...kanbanKeys.all, project, view] as const,
	board: (project: number, view: number, params: TaskFilterParams = {}) =>
		[...kanbanKeys.view(project, view), params] as const,
	projectOf: (key: QueryKey): number | undefined => key[1] as number | undefined,
	viewOf: (key: QueryKey): number | undefined => key[2] as number | undefined,
	paramsOf: (key: QueryKey): TaskFilterParams | undefined => key[3] as TaskFilterParams | undefined,
}

// Own key root: everything under kanbanKeys holds BoardData.
export const bucketKeys = {
	all: ['buckets'] as const,
	list: (project: number, view: number) => [...bucketKeys.all, project, view] as const,
}

export function bucketsQuery(project: number, view: number) {
	return queryOptions({
		queryKey: bucketKeys.list(project, view),
		queryFn: async ({signal}): Promise<Bucket[]> =>
			(await bucketsList({path: {project, view}, signal})).data.items ?? [],
		enabled: project !== 0 && view !== 0,
	})
}

export function kanbanQuery(project: number, view: number, params: TaskFilterParams = {}) {
	return queryOptions({
		queryKey: kanbanKeys.board(project, view, params),
		queryFn: async ({signal}): Promise<BoardData> => {
			const {data} = await projectViewBucketsTasksList({
				path: {project, view},
				query: {...params, ...BUCKET_TASK_PARAMS},
				signal,
			})
			return {buckets: (data.items ?? []).map(normalizeBucket)}
		},
		enabled: project !== 0 && view !== 0,
	})
}
