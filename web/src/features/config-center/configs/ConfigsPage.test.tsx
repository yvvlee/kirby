import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as configsApi from '@/api/configs'
import * as membersApi from '@/api/project-members'
import * as projectsApi from '@/api/projects'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import ConfigsPage from './ConfigsPage'

vi.mock('@/auth/auth-state', () => ({ useAuth: () => ({ user: { id: 1 } }) }))
vi.mock('@/api/configs', () => ({
  createConfig: vi.fn(),
  deleteConfig: vi.fn(),
  listConfigs: vi.fn(),
}))
vi.mock('@/api/projects', () => ({
  getProject: vi.fn(),
  updateProject: vi.fn(),
}))
vi.mock('@/api/project-members', () => ({
  listProjectMembers: vi.fn(),
}))

const environment = { id: 11, project_id: 7, key: 'dev', name: 'Development', enabled: true, version: 1 }
const environmentValue: EnvironmentContextValue = {
  available: [environment],
  current: environment,
  currentId: 11,
  permissions: ['config:read', 'config:write', 'project:api_key:read'],
  switching: false,
  initialized: true,
  error: null,
  hasPermission: (permission) => ['config:read', 'config:write', 'project:api_key:read'].includes(permission),
  loadAvailable: async () => [environment],
  select: async () => environment,
  resetScope: async () => undefined,
}

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <AntdApp>
      <QueryClientProvider client={client}>
        <EnvironmentContext.Provider value={environmentValue}>
          <MemoryRouter initialEntries={['/projects/7/configs']}>
            <Routes>
              <Route path="/projects/:projectId/configs" element={<ConfigsPage />} />
            </Routes>
          </MemoryRouter>
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

describe('ConfigsPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(projectsApi.getProject).mockResolvedValue({ project: { id: 7, key: 'Demo', name: 'Demo Project', version: 1 } } as never)
    vi.mocked(configsApi.listConfigs).mockResolvedValue({ list: [] } as never)
    vi.mocked(membersApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'alice' } }],
    } as never)
  })

  it('shows project sub-navigation tabs, keeps Search non-primary, and renders create errors inside modal', async () => {
    vi.mocked(configsApi.createConfig).mockRejectedValue(new Error('key already exists'))
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByRole('heading', { name: 'Demo Project' })).toBeInTheDocument()
    const tabLabels = Array.from(document.querySelectorAll('.page-header-tab')).map((node) => node.textContent?.trim())
    expect(tabLabels).toEqual(['配置', '项目成员', '环境权限', '环境管理', 'API Key', '项目设置'])
    expect(screen.getByRole('link', { name: '配置' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByRole('link', { name: '项目成员' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '环境权限' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '环境管理' })).toHaveAttribute('href', '/projects/7/environments')
    expect(screen.getByRole('link', { name: 'API Key' })).toHaveAttribute('href', '/projects/7/api-keys')
    expect(screen.getByRole('link', { name: '项目设置' })).toHaveAttribute('href', '/projects/7/settings')

    const searchBtn = screen.getByRole('button', { name: /搜\s*索/ })
    expect(searchBtn).not.toHaveClass('ant-btn-primary')
    const createBtn = screen.getByRole('button', { name: '创建配置' })
    expect(createBtn).toHaveClass('ant-btn-primary')

    await user.click(createBtn)
    const dialog = await screen.findByRole('dialog', { name: '创建配置' })
    await user.type(within(dialog).getByLabelText('配置标识'), 'NewKey')
    await user.click(within(dialog).getByRole('button', { name: /确\s*定|OK/i }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('key already exists')
  })
})
