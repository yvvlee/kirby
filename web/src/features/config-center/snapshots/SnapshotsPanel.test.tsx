import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as snapshotImports from '@/api/snapshot-imports'
import * as snapshotsApi from '@/api/snapshots'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import { formatDateTime } from '@/utils/format-time'
import SnapshotsPanel from './SnapshotsPanel'

vi.mock('@/components/DiffEditor/DiffEditor', () => ({
  default: ({
    leftTitle,
    rightTitle,
    leftValue,
    rightValue,
  }: {
    leftTitle?: React.ReactNode
    rightTitle?: React.ReactNode
    leftValue?: unknown
    rightValue?: unknown
  }) => (
    <div data-testid="diff-editor-mock">
      {leftTitle ? <div data-testid="diff-left-title">{leftTitle}</div> : null}
      {rightTitle ? <div data-testid="diff-right-title">{rightTitle}</div> : null}
      <pre data-testid="diff-left-value">{JSON.stringify(leftValue)}</pre>
      <pre data-testid="diff-right-value">{JSON.stringify(rightValue)}</pre>
    </div>
  ),
}))

vi.mock('@/api/snapshots', () => ({
  createSnapshot: vi.fn(),
  deleteSnapshot: vi.fn(),
  getCurrentSnapshot: vi.fn(),
  getSnapshot: vi.fn(),
  listSnapshots: vi.fn(),
  loadSnapshot: vi.fn(),
  previewCreatingSnapshot: vi.fn(),
}))

vi.mock('@/api/snapshot-imports', () => ({
  createImportIdempotencyKey: vi.fn(() => 'idem-key'),
  exportSnapshot: vi.fn(),
  importSnapshot: vi.fn(),
  publishSnapshot: vi.fn(),
  unpublishSnapshot: vi.fn(),
}))

const environment = { id: 11, key: 'prod', name: 'Production', enabled: true, version: 1 }
const environmentValue: EnvironmentContextValue = {
  available: [environment],
  current: environment,
  currentId: 11,
  permissions: ['snapshot:read', 'snapshot:write', 'snapshot:publish', 'snapshot:export'],
  switching: false,
  initialized: true,
  error: null,
  hasPermission: (permission) => ['snapshot:read', 'snapshot:write', 'snapshot:publish', 'snapshot:export'].includes(permission),
  loadAvailable: async () => [environment],
  select: async () => environment,
  resetScope: async () => undefined,
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <AntdApp>
      <QueryClientProvider client={client}>
        <EnvironmentContext.Provider value={environmentValue}>
          <SnapshotsPanel projectId={7} configId={9} />
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

function makeStringSnapshotContent(value: string): string {
  return JSON.stringify({
    config: {
      id: '9',
      projectID: '7',
      key: 'greeting',
      description: 'Greeting',
      isArray: false,
      type: { baseType: 'STRING' },
      value,
    },
    structures: [],
    enums: [],
    tree: {
      value: { key: 'greeting', name: '配置值', type: { baseType: 'STRING' } },
      children: [],
    },
  })
}

describe('SnapshotsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(snapshotsApi.listSnapshots).mockResolvedValue({
      list: [
        {
          id: 101,
          description: 'Release v1',
          version: 3,
          createdBy: 'alice',
          createdAt: '2026-11-19T12:00:00Z',
          tags: ['RELEASE'],
          status: 'UNRELEASED',
        },
        {
          id: 102,
          description: 'Live v2',
          version: 4,
          createdBy: 'bob',
          createdAt: '2026-11-19T13:00:00Z',
          tags: ['RELEASE'],
          status: 'RELEASED',
        },
      ],
      page: { page: 1, limit: 10, total: 2 },
    } as never)
  })

  it('requires explicit confirmation before publishing or unpublishing a snapshot', async () => {
    vi.mocked(snapshotImports.publishSnapshot).mockResolvedValue({ snapshot: { id: 101 } } as never)
    vi.mocked(snapshotImports.unpublishSnapshot).mockResolvedValue({ snapshot: { id: 102 } } as never)
    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '发布' }))
    const publishDialog = await screen.findByRole('dialog')
    expect(within(publishDialog).getByText(/Production/)).toBeInTheDocument()
    expect(within(publishDialog).getByText(/Release v1/)).toBeInTheDocument()
    expect(snapshotImports.publishSnapshot).not.toHaveBeenCalled()

    await user.click(within(publishDialog).getByRole('button', { name: /发\s*布/ }))
    await waitFor(() => expect(snapshotImports.publishSnapshot).toHaveBeenCalledWith(11, 101, 3))

    await user.click(screen.getByRole('button', { name: /下\s*线/ }))
    const unpublishDialog = await screen.findByRole('dialog')
    expect(within(unpublishDialog).getByText(/Production/)).toBeInTheDocument()
    expect(within(unpublishDialog).getByText(/Live v2/)).toBeInTheDocument()
    expect(snapshotImports.unpublishSnapshot).not.toHaveBeenCalled()

    await user.click(within(unpublishDialog).getByRole('button', { name: /下\s*线/ }))
    await waitFor(() => expect(snapshotImports.unpublishSnapshot).toHaveBeenCalledWith(11, 102, 4))
  })

  it('collapses secondary row actions into a More dropdown and shows create errors inside the modal', async () => {
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockResolvedValue({ snapshot: { content: makeStringSnapshotContent('"v1"') } } as never)
    vi.mocked(snapshotsApi.previewCreatingSnapshot).mockResolvedValue({ content: makeStringSnapshotContent('"v2"') } as never)
    vi.mocked(snapshotsApi.createSnapshot).mockRejectedValue(new Error('duplicate snapshot'))
    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    expect(screen.queryByRole('button', { name: '还原' })).not.toBeInTheDocument()
    const moreButtons = screen.getAllByRole('button', { name: '更多' })
    await user.click(moreButtons[0]!)
    expect(await screen.findByRole('menuitem', { name: /还原/ })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: /导出/ })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: /导入到环境/ })).toBeInTheDocument()
    expect(screen.getByRole('menuitem', { name: /删除/ })).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: /创建快照/ }))
    const createDialog = await screen.findByRole('dialog', { name: '创建快照' })
    await user.click(within(createDialog).getByRole('combobox'))
    await user.click(await screen.findByTitle('发布版本'))
    await user.type(within(createDialog).getByLabelText('快照描述'), 'New snapshot')
    await user.click(within(createDialog).getByRole('button', { name: /创\s*建/ }))

    expect(await within(createDialog).findByRole('alert')).toHaveTextContent('duplicate snapshot')
  })

  it('passes environment and snapshot metadata titles to DiffEditor in create and compare modals', async () => {
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockResolvedValue({ snapshot: { content: makeStringSnapshotContent('"v1"') } } as never)
    vi.mocked(snapshotsApi.previewCreatingSnapshot).mockResolvedValue({ content: makeStringSnapshotContent('"v2"') } as never)
    vi.mocked(snapshotsApi.getSnapshot).mockResolvedValue({ snapshot: { content: makeStringSnapshotContent('"v2"') } } as never)
    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    expect(screen.queryByText('快照用于比较、还原、发布和跨环境复用配置。')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: /创建快照/ }))
    const createDialog = await screen.findByRole('dialog', { name: '创建快照' })
    expect(within(createDialog).queryByText('左侧是当前配置，右侧是待创建快照。')).not.toBeInTheDocument()
    expect(await within(createDialog).findByTestId('diff-left-title')).toHaveTextContent('当前配置（Production）')
    expect(within(createDialog).getByTestId('diff-right-title')).toHaveTextContent('待创建快照')
    await user.click(within(createDialog).getByRole('button', { name: /Cancel|取\s*消/ }))

    const compareButtons = screen.getAllByRole('button', { name: /比\s*较/ })
    await user.click(compareButtons[0]!)
    const compareDialog = await screen.findByRole('dialog', { name: '比较快照' })
    expect(within(compareDialog).queryByText('左侧是当前配置，右侧是所选快照。')).not.toBeInTheDocument()
    expect(await within(compareDialog).findByTestId('diff-left-title')).toHaveTextContent('当前配置（Production）')
    const compareRightTitle = within(compareDialog).getByTestId('diff-right-title')
    expect(compareRightTitle).toHaveTextContent('快照 #101')
    expect(compareRightTitle).toHaveTextContent('Release v1')
    expect(compareRightTitle).toHaveTextContent(formatDateTime('2026-11-19T12:00:00Z', 'zh-CN'))
  })

  it('pre-fills description, tags, and default FAIL conflictStrategy when opening the import modal', async () => {
    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    const moreButtons = screen.getAllByRole('button', { name: '更多' })
    await user.click(moreButtons[0]!)
    await user.click(await screen.findByRole('menuitem', { name: /导入到环境/ }))

    const importDialog = await screen.findByRole('dialog', { name: '导入快照到目标环境' })
    await waitFor(() => expect(within(importDialog).getByLabelText('快照描述')).toHaveValue('Release v1'))
    expect(within(importDialog).getByDisplayValue('【Production】环境 / 【Release v1(id: 101)】')).toBeInTheDocument()
    expect(within(importDialog).getByText('冲突时报错并创建新配置')).toBeInTheDocument()
    expect(within(importDialog).getByText('发布版本')).toBeInTheDocument()
  })

  it('ignores stale out-of-order compare responses', async () => {
    let rejectFirst!: (reason?: unknown) => void
    const firstCompare = new Promise((_, reject) => {
      rejectFirst = reject
    })
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockResolvedValue({ snapshot: { content: makeStringSnapshotContent('"v1"') } } as never)
    vi.mocked(snapshotsApi.getSnapshot)
      .mockImplementationOnce(() => firstCompare as never)
      .mockResolvedValueOnce({ snapshot: { content: makeStringSnapshotContent('"v2"') } } as never)

    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    const compareButtons = screen.getAllByRole('button', { name: /比\s*较/ })
    await user.click(compareButtons[0]!)
    const firstDialog = await screen.findByRole('dialog', { name: '比较快照' })
    await user.click(within(firstDialog).getByRole('button', { name: /Close|关\s*闭/i }))

    await user.click(compareButtons[1]!)
    const secondDialog = await screen.findByRole('dialog', { name: '比较快照' })
    expect(await within(secondDialog).findByTestId('diff-right-title')).toHaveTextContent('快照 #102')

    rejectFirst(new Error('stale compare error'))
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(within(secondDialog).queryByRole('alert')).not.toBeInTheDocument()
    expect(within(secondDialog).getByTestId('diff-right-title')).toHaveTextContent('快照 #102')
  })

  it('allows creating the first snapshot when no current snapshot exists yet', async () => {
    vi.mocked(snapshotsApi.listSnapshots).mockResolvedValue({
      list: [],
      page: { page: 1, limit: 10, total: 0 },
    } as never)
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockRejectedValue({
      response: {
        status: 404,
        data: { reason: 'ResourceNotFound', metadata: { resource: 'snapshot' } },
      },
    })
    vi.mocked(snapshotsApi.previewCreatingSnapshot).mockResolvedValue({ content: makeStringSnapshotContent('"initial"') } as never)
    vi.mocked(snapshotsApi.createSnapshot).mockResolvedValue({ snapshot: { id: 1 } } as never)

    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('当前配置还没有快照')
    await user.click(screen.getByRole('button', { name: /创建快照/ }))
    const createDialog = await screen.findByRole('dialog', { name: '创建快照' })

    const leftForm = await within(createDialog).findByTestId('snapshot-form-left')
    const rightForm = within(createDialog).getByTestId('snapshot-form-right')
    expect(within(leftForm).getByText('无当前快照')).toBeInTheDocument()
    await waitFor(() => expect(within(rightForm).getByDisplayValue('initial')).toBeDisabled())
    expect(await within(createDialog).findByTestId('diff-left-title')).toHaveTextContent('无当前快照')
    expect(within(createDialog).getByTestId('diff-right-title')).toHaveTextContent('待创建快照')
    expect(within(createDialog).getByTestId('diff-left-value')).toHaveTextContent('{}')
    expect(within(createDialog).getByTestId('diff-right-value')).toHaveTextContent('"initial"')
    expect(within(createDialog).queryByRole('alert')).not.toBeInTheDocument()

    await user.click(within(createDialog).getByRole('combobox'))
    await user.click(await screen.findByTitle('发布版本'))
    await user.type(within(createDialog).getByLabelText('快照描述'), 'Initial snapshot')
    await user.click(within(createDialog).getByRole('button', { name: /创\s*建/ }))

    await waitFor(() =>
      expect(snapshotsApi.createSnapshot).toHaveBeenCalledWith(11, {
        configID: 9,
        projectID: 7,
        description: 'Initial snapshot',
        tags: ['RELEASE'],
      }),
    )
  })

  it('still surfaces non-snapshot errors from getCurrentSnapshot in create modal', async () => {
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockRejectedValue({
      response: {
        status: 404,
        data: { reason: 'ResourceNotFound', metadata: { resource: 'environment' } },
      },
    })
    vi.mocked(snapshotsApi.previewCreatingSnapshot).mockResolvedValue({ content: '{"key":"test"}' } as never)

    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    await user.click(screen.getByRole('button', { name: /创建快照/ }))
    const createDialog = await screen.findByRole('dialog', { name: '创建快照' })

    expect(await within(createDialog).findByRole('alert')).toBeInTheDocument()
    expect(within(createDialog).queryByTestId('diff-editor-mock')).not.toBeInTheDocument()
  })

  it('renders disabled forms side-by-side and diffs only the final config value JSON', async () => {
    const buildSnapshotContent = (value: string) => JSON.stringify({
      config: {
        id: '9',
        projectID: '7',
        key: 'profile',
        description: 'User profile',
        isArray: false,
        type: { structureKey: 'User' },
        value,
      },
      structures: [
        {
          id: '1',
          configID: '9',
          key: 'User',
          name: 'User',
          fields: [
            { key: 'name', name: '姓名', type: { baseType: 'STRING' } },
            { key: 'age', name: '年龄', type: { baseType: 'INT' } },
          ],
        },
      ],
      enums: [],
      tree: {
        value: { key: 'profile', name: '配置值', type: { structureKey: 'User' } },
        children: [
          { value: { key: 'name', name: '姓名', type: { baseType: 'STRING' } }, children: [] },
          { value: { key: 'age', name: '年龄', type: { baseType: 'INT' } }, children: [] },
        ],
      },
    })

    vi.mocked(snapshotsApi.getCurrentSnapshot).mockResolvedValue({
      snapshot: { content: buildSnapshotContent('{"name":"Ada","age":42}') },
    } as never)
    vi.mocked(snapshotsApi.getSnapshot).mockResolvedValue({
      snapshot: { content: buildSnapshotContent('{"name":"Grace","age":36}') },
    } as never)

    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    const compareButtons = screen.getAllByRole('button', { name: /比\s*较/ })
    await user.click(compareButtons[0]!)

    const compareDialog = await screen.findByRole('dialog', { name: '比较快照' })
    const leftForm = await within(compareDialog).findByTestId('snapshot-form-left')
    const rightForm = within(compareDialog).getByTestId('snapshot-form-right')

    await waitFor(() => {
      const leftInput = within(leftForm).getByDisplayValue('Ada')
      const rightInput = within(rightForm).getByDisplayValue('Grace')
      expect(leftInput).toBeDisabled()
      expect(rightInput).toBeDisabled()
    })

    const leftJson = await within(compareDialog).findByTestId('diff-left-value')
    const rightJson = within(compareDialog).getByTestId('diff-right-value')
    expect(leftJson).toHaveTextContent('{"name":"Ada","age":42}')
    expect(rightJson).toHaveTextContent('{"name":"Grace","age":36}')
    expect(leftJson.textContent).not.toContain('structures')
    expect(rightJson.textContent).not.toContain('tree')
  })

  it('distinguishes invalid snapshot data errors from an empty snapshot', async () => {
    vi.mocked(snapshotsApi.getCurrentSnapshot).mockResolvedValue({
      snapshot: { content: makeStringSnapshotContent('"valid"') },
    } as never)
    vi.mocked(snapshotsApi.getSnapshot).mockResolvedValue({
      snapshot: { content: JSON.stringify({ config: { key: 'greeting', value: '"broken"' } }) },
    } as never)

    const user = userEvent.setup()
    renderPanel()

    await screen.findByText('Release v1')
    const compareButtons = screen.getAllByRole('button', { name: /比\s*较/ })
    await user.click(compareButtons[0]!)

    const compareDialog = await screen.findByRole('dialog', { name: '比较快照' })
    const leftForm = await within(compareDialog).findByTestId('snapshot-form-left')
    const rightForm = within(compareDialog).getByTestId('snapshot-form-right')

    await waitFor(() => expect(within(leftForm).getByDisplayValue('valid')).toBeDisabled())
    expect(within(leftForm).queryByRole('alert')).not.toBeInTheDocument()

    const rightAlert = within(rightForm).getByRole('alert')
    expect(rightAlert).toHaveTextContent('快照数据异常，无法渲染表单')
    expect(rightAlert).toHaveTextContent('快照数据缺少表单结构 tree')
    expect(within(rightForm).queryByText('无当前快照')).not.toBeInTheDocument()
    expect(within(compareDialog).getByTestId('diff-right-value')).toHaveTextContent('"broken"')
  })
})
