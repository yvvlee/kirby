import { App as AntdApp } from 'antd'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as projectApi from '@/api/projects'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import ProjectsPage from './ProjectsPage'

vi.mock('@/auth/auth-state', () => ({
  useAuth: () => ({
    user: { id: 1, username: 'admin', nickname: 'Admin' },
  }),
}))

vi.mock('@/api/projects', () => ({
  listProjects: vi.fn(),
  createProject: vi.fn(),
}))

function createEnvContext(): EnvironmentContextValue {
  const prod = { id: 11, projectID: 7, key: 'prod', name: 'Production', enabled: true, version: 1 }
  const disabled = { id: 12, projectID: 7, key: 'dev', name: 'Dev Disabled', enabled: false, version: 1 }
  return {
    available: [prod, disabled],
    current: prod,
    currentId: 11,
    permissions: [],
    switching: false,
    initialized: true,
    error: null,
    hasPermission: () => false,
    loadAvailable: vi.fn().mockResolvedValue([prod, disabled]),
    select: vi.fn().mockResolvedValue(prod),
    resetScope: vi.fn().mockResolvedValue(undefined),
  }
}

function renderProjects(envValue = createEnvContext()) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return {
    envValue,
    ...render(
      <AntdApp>
        <QueryClientProvider client={queryClient}>
          <EnvironmentContext.Provider value={envValue}>
            <MemoryRouter initialEntries={['/projects']}>
              <Routes>
                <Route path="/projects" element={<ProjectsPage />} />
                <Route path="/projects/:projectId/configs" element={<div>Configs target</div>} />
              </Routes>
            </MemoryRouter>
          </EnvironmentContext.Provider>
        </QueryClientProvider>
      </AntdApp>,
    ),
  }
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(projectApi.listProjects).mockResolvedValue({
    list: [{ id: 7, key: 'Demo', name: '示例项目', description: 'Desc', version: 1 }],
  })
})

describe('ProjectsPage', () => {
  it('renders EnvironmentTag chips, single primary CTA, Space key navigation, and modal error inside dialog', async () => {
    vi.mocked(projectApi.createProject).mockRejectedValueOnce(new Error('Project key already exists'))
    const user = userEvent.setup()
    const { envValue } = renderProjects()

    const createBtn = screen.getByRole('button', { name: '创建项目' })
    const searchInput = screen.getByRole('textbox', { name: '按名称或描述搜索' })
    expect(searchInput).toBeInTheDocument()
    expect(screen.queryByText('每个项目可以包含多个环境，并独立管理配置和运行时访问权限。')).not.toBeInTheDocument()
    const card = await screen.findByRole('link', { name: /示例项目/ })
    const searchBtn = screen.getByRole('button', { name: /搜\s*索/ })
    expect(createBtn).toHaveClass('ant-btn-primary')
    expect(searchBtn).not.toHaveClass('ant-btn-primary')
    const prodChip = within(card).getByText('Production')
    const disabledChip = within(card).getByText('Dev Disabled')
    expect(prodChip).toHaveClass('environment-tag')
    expect(disabledChip).toHaveClass('environment-tag', 'is-disabled')
    expect(disabledChip.closest('button')).toBeDisabled()

    await user.click(createBtn)
    const dialog = await screen.findByRole('dialog', { name: '创建项目' })
    expect(screen.getAllByLabelText('项目名称')).toHaveLength(1)
    await user.type(within(dialog).getByLabelText('项目标识'), 'NewProj')
    await user.type(within(dialog).getByLabelText('项目名称'), 'New Project')
    await user.click(within(dialog).getByRole('button', { name: '保 存' }))
    const alert = await within(dialog).findByRole('alert')
    expect(alert).toHaveTextContent('Project key already exists')

    await user.click(within(dialog).getByRole('button', { name: /取\s*消|Cancel/ }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())

    fireEvent.keyDown(card, { key: ' ' })
    await waitFor(() => expect(envValue.select).toHaveBeenCalledWith(11))
    expect(await screen.findByText('Configs target')).toBeInTheDocument()
  })

  it('shows error message and stays on page when environment.select rejects', async () => {
    const envValue = createEnvContext()
    envValue.select = vi.fn().mockRejectedValueOnce(new Error('Switch environment failed'))
    const user = userEvent.setup()
    renderProjects(envValue)

    const card = await screen.findByRole('link', { name: /示例项目/ })
    await user.click(card)

    await waitFor(() => expect(envValue.select).toHaveBeenCalledWith(11))
    expect(await screen.findByText('Switch environment failed')).toBeInTheDocument()
    expect(screen.queryByText('Configs target')).not.toBeInTheDocument()
  })
})
