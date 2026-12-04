import { StrictMode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as enumsApi from '@/api/enums'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import EnumsPanel from './EnumsPanel'

vi.mock('@/api/enums', () => ({
  createEnum: vi.fn(),
  deleteEnum: vi.fn(),
  listEnums: vi.fn(),
  updateEnum: vi.fn(),
}))

const environment = { id: 11, key: 'dev', name: 'Development', enabled: true, version: 1 }
const environmentValue: EnvironmentContextValue = {
  available: [environment],
  current: environment,
  currentId: 11,
  permissions: ['enum:write'],
  switching: false,
  initialized: true,
  error: null,
  hasPermission: (permission) => permission === 'enum:write',
  loadAvailable: async () => [environment],
  select: async () => environment,
  resetScope: async () => undefined,
}

function renderPanel() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <StrictMode>
      <AntdApp>
        <QueryClientProvider client={client}>
          <EnvironmentContext.Provider value={environmentValue}>
            <EnumsPanel projectId={7} configId={9} />
          </EnvironmentContext.Provider>
        </QueryClientProvider>
      </AntdApp>
    </StrictMode>,
  )
}

describe('EnumsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(enumsApi.listEnums).mockResolvedValue({ list: [] } as never)
  })

  it('initializes create modal with empty fields and one empty enum value row', async () => {
    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '创建枚举' }))
    const dialog = await screen.findByRole('dialog', { name: '创建枚举' })

    expect(within(dialog).getByLabelText('枚举标识')).toHaveValue('')
    expect(within(dialog).getByLabelText('枚举标识')).not.toBeDisabled()
    expect(within(dialog).getByLabelText('枚举名称')).toHaveValue('')
    expect(within(dialog).getByLabelText('枚举描述')).toHaveValue('')

    const rows = dialog.querySelectorAll('.editor-row.enum-value-row')
    expect(rows).toHaveLength(1)
    expect(within(dialog).getByLabelText('第 1 个显示文本')).toHaveValue('')
    expect(within(dialog).getByLabelText('第 1 个枚举值')).toHaveValue('')
    expect(within(dialog).getByLabelText('第 1 个描述')).toHaveValue('')
  })

  it('displays existing enum metadata and all enum value rows when editing', async () => {
    vi.mocked(enumsApi.listEnums).mockResolvedValue({
      list: [
        {
          id: 21,
          key: 'PublishStatus',
          name: '发布状态',
          description: 'Snapshot lifecycle status',
          version: 4,
          values: [
            { label: '启用', value: 'ENABLED', description: 'Active state' },
            { label: '禁用', value: 'DISABLED', description: 'Inactive state' },
          ],
        },
      ],
    } as never)

    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const dialog = await screen.findByRole('dialog', { name: '编辑枚举' })

    await waitFor(() => expect(within(dialog).getByLabelText('枚举标识')).toHaveValue('PublishStatus'))
    expect(within(dialog).getByLabelText('枚举标识')).toBeDisabled()
    expect(within(dialog).getByLabelText('枚举名称')).toHaveValue('发布状态')
    expect(within(dialog).getByLabelText('枚举描述')).toHaveValue('Snapshot lifecycle status')

    const rows = dialog.querySelectorAll('.editor-row.enum-value-row')
    expect(rows).toHaveLength(2)
    expect(within(dialog).getByLabelText('第 1 个显示文本')).toHaveValue('启用')
    expect(within(dialog).getByLabelText('第 1 个枚举值')).toHaveValue('ENABLED')
    expect(within(dialog).getByLabelText('第 1 个描述')).toHaveValue('Active state')
    expect(within(dialog).getByLabelText('第 2 个显示文本')).toHaveValue('禁用')
    expect(within(dialog).getByLabelText('第 2 个枚举值')).toHaveValue('DISABLED')
    expect(within(dialog).getByLabelText('第 2 个描述')).toHaveValue('Inactive state')

    await user.click(within(dialog).getByRole('button', { name: /Cancel|取\s*消/ }))
    await user.click(screen.getByRole('button', { name: '创建枚举' }))
    const createDialog = await screen.findByRole('dialog', { name: '创建枚举' })
    await waitFor(() => expect(within(createDialog).getByLabelText('枚举标识')).toHaveValue(''))
    expect(within(createDialog).getByLabelText('枚举名称')).toHaveValue('')
    expect(within(createDialog).getByLabelText('枚举描述')).toHaveValue('')
    expect(createDialog.querySelectorAll('.editor-row.enum-value-row')).toHaveLength(1)
    expect(within(createDialog).getByLabelText('第 1 个显示文本')).toHaveValue('')
  })
})
