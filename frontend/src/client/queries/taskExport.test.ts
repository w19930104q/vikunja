import {beforeEach, describe, expect, it, vi} from 'vitest'

import {downloadTaskExport} from './taskExport'
import {downloadBlob} from '@/helpers/downloadBlob'

const sdk = vi.hoisted(() => ({
	projectTasksExport: vi.fn(),
	tasksExport: vi.fn(),
}))

vi.mock('@/client/generated', () => sdk)
vi.mock('@/helpers/downloadBlob', () => ({downloadBlob: vi.fn()}))

beforeEach(() => {
	vi.mocked(downloadBlob).mockClear()
	URL.createObjectURL = vi.fn(() => 'blob:task-export')
	URL.revokeObjectURL = vi.fn()
})

describe('downloadTaskExport', () => {
	it('uses the project-scoped generated operation and server filename', async () => {
		const blob = new Blob(['task,title\n'], {type: 'text/csv;charset=utf-8'})
		const response = new Response(blob, {
			headers: {
				'Content-Disposition': 'attachment; filename="vikunja-tasks-project-1-20260101-000000.csv"',
			},
		})
		sdk.projectTasksExport.mockResolvedValue({data: blob, response})

		const filename = await downloadTaskExport({
			projectId: 1,
			format: 'csv',
			descriptionFormat: 'markdown',
			createdFrom: '2026-01-01',
			createdTo: '2026-01-31',
		})

		expect(sdk.projectTasksExport).toHaveBeenCalledWith({
			path: {project: 1},
			query: {
				format: 'csv',
				description_format: 'markdown',
				created_from: '2026-01-01',
				created_to: '2026-01-31',
			},
			parseAs: 'blob',
		})
		expect(filename).toBe('vikunja-tasks-project-1-20260101-000000.csv')
		expect(downloadBlob).toHaveBeenCalledWith('blob:task-export', filename)
	})

	it('uses the global operation and a fallback JSON filename when disposition is absent', async () => {
		const blob = new Blob(['{"tasks":[]}'], {type: 'application/json'})
		sdk.tasksExport.mockResolvedValue({data: blob, response: new Response(blob)})

		const filename = await downloadTaskExport({format: 'json'})

		expect(sdk.tasksExport).toHaveBeenCalledWith({
			query: {format: 'json'},
			parseAs: 'blob',
		})
		expect(filename).toBe('vikunja-tasks.json')
		expect(downloadBlob).toHaveBeenCalledWith('blob:task-export', 'vikunja-tasks.json')
	})

	it('rejects a response that is not a blob', async () => {
		sdk.projectTasksExport.mockResolvedValue({data: {detail: 'forbidden'}, response: new Response()})
		await expect(downloadTaskExport({projectId: 1, format: 'csv'})).rejects.toThrow('Task export response was not a blob')
		expect(downloadBlob).not.toHaveBeenCalled()
	})
})
