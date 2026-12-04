import { StrictMode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as modelsApi from '@/api/models'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import ModelsPanel from './ModelsPanel'

vi.mock('@/api/models', () => ({
  createModel: vi.fn(),
  deleteModel: vi.fn(),
  listModels: vi.fn(),
  updateModel: vi.fn(),
}))

const environment = { id: 11, key: 'dev', name: 'Development', enabled: true, version: 1 }
const environmentValue: EnvironmentContextValue = {
  available: [environment],
  current: environment,
  currentId: 11,
  permissions: ['structure:write'],
  switching: false,
  initialized: true,
  error: null,
  hasPermission: (permission) => permission === 'structure:write',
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
            <ModelsPanel projectId={7} configId={9} />
          </EnvironmentContext.Provider>
        </QueryClientProvider>
      </AntdApp>
    </StrictMode>,
  )
}

describe('ModelsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(modelsApi.listModels).mockResolvedValue({ list: [] } as never)
  })

  it('transitions from compact create modal into wide edit drawer with field column headers and created model values', async () => {
    vi.mocked(modelsApi.createModel).mockResolvedValue({
      structure: { id: 31, key: 'Card', name: 'Card', description: 'Card description', version: 1, fields: [] },
    } as never)
    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '创建模型' }))
    expect(screen.queryByText('模型可以被当前配置的字段引用。')).not.toBeInTheDocument()
    const createDialog = await screen.findByRole('dialog', { name: '创建模型' })
    expect(within(createDialog).getByLabelText('模型标识')).toHaveValue('')
    expect(within(createDialog).getByLabelText('模型名称')).toHaveValue('')
    expect(within(createDialog).getByLabelText('模型描述')).toHaveValue('')
    await user.type(within(createDialog).getByLabelText('模型标识'), 'Card')
    await user.type(within(createDialog).getByLabelText('模型名称'), 'Card')
    await user.type(within(createDialog).getByLabelText('模型描述'), 'Card description')
    await user.click(within(createDialog).getByRole('button', { name: /创\s*建/ }))

    const editDrawer = await screen.findByRole('dialog', { name: '编辑模型' })
    await waitFor(() => expect(within(editDrawer).getByLabelText('模型标识')).toHaveValue('Card'))
    expect(within(editDrawer).getByLabelText('模型标识')).toBeDisabled()
    expect(within(editDrawer).getByLabelText('模型名称')).toHaveValue('Card')
    expect(within(editDrawer).getByLabelText('模型描述')).toHaveValue('Card description')
    expect(within(editDrawer).getByText('字段标识')).toBeInTheDocument()
    expect(within(editDrawer).getByText('排序')).toBeInTheDocument()
    expect(within(editDrawer).getByText('字段名称')).toBeInTheDocument()
    expect(within(editDrawer).getByText('字段类型')).toBeInTheDocument()

    const starterRows = editDrawer.querySelectorAll('.editor-row.model-field-row')
    expect(starterRows).toHaveLength(1)
    const starterRow = starterRows[0] as HTMLElement
    expect(within(starterRow).getByPlaceholderText('字段标识')).toHaveValue('')
    expect(within(starterRow).getByPlaceholderText('字段名称')).toHaveValue('')
    expect(within(starterRow).getByPlaceholderText('描述')).toHaveValue('')
    expect(within(starterRow).getByRole('checkbox', { name: '数组' })).not.toBeChecked()
    expect(within(starterRow).getByText('字符串')).toBeInTheDocument()
  })

  it('displays existing model metadata and all field values when opening the edit drawer', async () => {
    vi.mocked(modelsApi.listModels).mockResolvedValue({
      list: [
        {
          id: 41,
          key: 'HeroCard',
          name: '英雄卡片',
          description: 'Hero card config',
          version: 3,
          fields: [
            { key: 'title', name: '标题', description: 'Card title', is_array: false, type: { base_type: 'STRING' } },
            { key: 'scores', name: '分数列表', description: 'Score list', is_array: true, type: { base_type: 'INT' } },
          ],
        },
      ],
    } as never)

    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const editDrawer = await screen.findByRole('dialog', { name: '编辑模型' })
    await waitFor(() => expect(within(editDrawer).getByLabelText('模型标识')).toHaveValue('HeroCard'))
    expect(within(editDrawer).getByLabelText('模型标识')).toBeDisabled()
    expect(within(editDrawer).getByLabelText('模型名称')).toHaveValue('英雄卡片')
    expect(within(editDrawer).getByLabelText('模型描述')).toHaveValue('Hero card config')

    const rows = editDrawer.querySelectorAll('.editor-row.model-field-row')
    expect(rows).toHaveLength(2)

    const firstRow = rows[0] as HTMLElement
    expect(within(firstRow).getByPlaceholderText('字段标识')).toHaveValue('title')
    expect(within(firstRow).getByPlaceholderText('字段名称')).toHaveValue('标题')
    expect(within(firstRow).getByPlaceholderText('描述')).toHaveValue('Card title')
    expect(within(firstRow).getByRole('checkbox', { name: '数组' })).not.toBeChecked()
    expect(within(firstRow).getByText('字符串')).toBeInTheDocument()

    const secondRow = rows[1] as HTMLElement
    expect(within(secondRow).getByPlaceholderText('字段标识')).toHaveValue('scores')
    expect(within(secondRow).getByPlaceholderText('字段名称')).toHaveValue('分数列表')
    expect(within(secondRow).getByPlaceholderText('描述')).toHaveValue('Score list')
    expect(within(secondRow).getByRole('checkbox', { name: '数组' })).toBeChecked()
    expect(within(secondRow).getByText('整数')).toBeInTheDocument()
  })

  it('reorders fields via drag-and-drop while keeping accessible up/down buttons', async () => {
    vi.mocked(modelsApi.listModels).mockResolvedValue({
      list: [
        {
          id: 31,
          key: 'Card',
          name: 'Card',
          description: '',
          version: 2,
          fields: [
            { key: 'title', name: 'Title', description: '', is_array: false, type: { base_type: 'STRING' } },
            { key: 'count', name: 'Count', description: '', is_array: false, type: { base_type: 'INT' } },
          ],
        },
      ],
    } as never)
    vi.mocked(modelsApi.updateModel).mockResolvedValue({ structure: { id: 31 } } as never)

    const user = userEvent.setup()
    renderPanel()

    await user.click(await screen.findByRole('button', { name: '编辑' }))
    const editDrawer = await screen.findByRole('dialog', { name: '编辑模型' })
    const handles = await within(editDrawer).findAllByRole('button', { name: '拖拽排序' })
    expect(handles).toHaveLength(2)
    expect(handles[0]).toHaveAttribute('draggable', 'true')

    const rows = editDrawer.querySelectorAll('.editor-row.model-field-row')
    expect(rows).toHaveLength(2)

    const dataTransfer = {
      effectAllowed: 'none',
      dropEffect: 'none',
      setData: vi.fn(),
      getData: vi.fn(() => '0'),
      setDragImage: vi.fn(),
    }

    fireEvent.dragStart(handles[0]!, { dataTransfer })
    expect(rows[0]).toHaveClass('is-dragging')

    fireEvent.dragOver(rows[1]!, { dataTransfer })
    expect(rows[1]).toHaveClass('is-drag-over')

    fireEvent.drop(rows[1]!, { dataTransfer })
    expect(rows[0]).not.toHaveClass('is-dragging')
    expect(rows[1]).not.toHaveClass('is-drag-over')

    await waitFor(() => {
      const keyInputs = within(editDrawer).getAllByPlaceholderText('字段标识') as HTMLInputElement[]
      expect(keyInputs.map((input) => input.value)).toEqual(['count', 'title'])
    })

    // Accessible up/down buttons still work for keyboard users
    const moveDownButtons = within(editDrawer).getAllByRole('button', { name: '下移字段' })
    await user.click(moveDownButtons[0]!)
    await waitFor(() => {
      const keyInputs = within(editDrawer).getAllByPlaceholderText('字段标识') as HTMLInputElement[]
      expect(keyInputs.map((input) => input.value)).toEqual(['title', 'count'])
    })

    // Drag back and save to verify submitted order
    const updatedHandles = within(editDrawer).getAllByRole('button', { name: '拖拽排序' })
    const updatedRows = editDrawer.querySelectorAll('.editor-row.model-field-row')
    fireEvent.dragStart(updatedHandles[0]!, { dataTransfer })
    fireEvent.dragOver(updatedRows[1]!, { dataTransfer })
    fireEvent.drop(updatedRows[1]!, { dataTransfer })

    await user.click(within(editDrawer).getByRole('button', { name: /保\s*存/ }))
    await waitFor(() => expect(modelsApi.updateModel).toHaveBeenCalledTimes(1))
    expect(modelsApi.updateModel).toHaveBeenCalledWith(11, expect.objectContaining({
      id: 31,
      fields: [
        expect.objectContaining({ key: 'count' }),
        expect.objectContaining({ key: 'title' }),
      ],
    }))
  })
})
