import {projectTasksExport, tasksExport} from '@/client/generated'
import type {TasksExportData} from '@/client/generated'
import {expectBlob} from './blobResponse'
import {downloadBlob} from '@/helpers/downloadBlob'

export type TaskExportFormat = 'csv' | 'json'
export type TaskExportDescriptionFormat = 'html' | 'markdown'

export interface TaskExportOptions {
	projectId?: number
	format: TaskExportFormat
	descriptionFormat?: TaskExportDescriptionFormat
	createdFrom?: string
	createdTo?: string
	dueFrom?: string
	dueTo?: string
}

type TaskExportQuery = NonNullable<TasksExportData['query']>

function buildQuery(options: TaskExportOptions): TaskExportQuery {
	const query: TaskExportQuery = {
		format: options.format,
	}
	if (options.descriptionFormat) {
		query.description_format = options.descriptionFormat
	}
	if (options.createdFrom) {
		query.created_from = options.createdFrom
	}
	if (options.createdTo) {
		query.created_to = options.createdTo
	}
	if (options.dueFrom) {
		query.due_from = options.dueFrom
	}
	if (options.dueTo) {
		query.due_to = options.dueTo
	}
	return query
}

function filenameFromDisposition(value: string | null): string | null {
	if (!value) {
		return null
	}
	const utf8Filename = /filename\*=UTF-8''([^;]+)/i.exec(value)
	if (utf8Filename?.[1]) {
		try {
			return decodeURIComponent(utf8Filename[1])
		} catch {
			return utf8Filename[1]
		}
	}
	const plainFilename = /filename="?([^";]+)"?/i.exec(value)
	return plainFilename?.[1] ?? null
}

/**
 * Downloads the streaming task archive through the generated v2 client.
 * The server supplies a timestamped filename; callers only need the filters.
 */
export async function downloadTaskExport(options: TaskExportOptions): Promise<string> {
	const query = buildQuery(options)
	const result = options.projectId
		? await projectTasksExport({
			path: {project: options.projectId},
			query,
			parseAs: 'blob',
		})
		: await tasksExport({
			query,
			parseAs: 'blob',
		})

	const blob = expectBlob(result.data, 'Task export')
	const fallbackFilename = `vikunja-tasks${options.projectId ? `-project-${options.projectId}` : ''}.${options.format}`
	const filename = filenameFromDisposition(result.response.headers.get('content-disposition')) ?? fallbackFilename
	const objectUrl = URL.createObjectURL(blob)
	downloadBlob(objectUrl, filename)
	// The click starts the browser download synchronously; keep the URL alive
	// briefly so slow browsers do not fail the download after revocation.
	window.setTimeout(() => URL.revokeObjectURL(objectUrl), 60_000)
	return filename
}
