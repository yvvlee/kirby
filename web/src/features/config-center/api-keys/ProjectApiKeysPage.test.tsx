import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { render, screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import * as apiKeysApi from '@/api/api-keys'
import * as membersApi from '@/api/project-members'
import * as projectsApi from '@/api/projects'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import ProjectApiKeysPage from './ProjectApiKeysPage'

vi.mock('@/auth/auth-state', () => ({ useAuth: () => ({ user: { id: 1 } }) }))
vi.mock('@/api/projects', () => ({ getProject: vi.fn() }))
vi.mock('@/api/project-members', () => ({ listProjectMembers: vi.fn() }))
vi.mock('@/api/api-keys', () => ({
  createProjectApiKey: vi.fn(),
  listProjectApiKeys: vi.fn(),
  revokeProjectApiKey: vi.fn(),
  rotateProjectApiKey: vi.fn(),
}))

const environment = { id: 11, project_id: 7, key: 'dev', name: 'Development', enabled: true, version: 1 }

function renderPage(permissions: string[]) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const envValue: EnvironmentContextValue = {
    available: [environment],
    current: environment,
    currentId: 11,
    permissions,
    switching: false,
    initialized: true,
    error: null,
    hasPermission: (permission) => permissions.includes(permission),
    loadAvailable: async () => [environment],
    select: async () => environment,
    resetScope: async () => undefined,
  }

  render(
    <AntdApp>
      <QueryClientProvider client={client}>
        <EnvironmentContext.Provider value={envValue}>
          <MemoryRouter initialEntries={['/projects/7/api-keys']}>
            <Routes>
              <Route path="/projects/:projectId/api-keys" element={<ProjectApiKeysPage />} />
            </Routes>
          </MemoryRouter>
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

describe('ProjectApiKeysPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(projectsApi.getProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: 'Demo Project', version: 1 },
    } as never)
    vi.mocked(membersApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'alice' } }],
    } as never)
    vi.mocked(apiKeysApi.listProjectApiKeys).mockResolvedValue({ list: [] })
  })

  it('renders API keys inline on a routed tab when permitted', async () => {
    renderPage(['project:api_key:read', 'project:api_key:manage'])

    expect(await screen.findByRole('heading', { name: 'Demo Project' })).toBeInTheDocument()
    const apiKeyTab = screen.getByRole('link', { name: 'API Key' })
    expect(apiKeyTab).toHaveAttribute('aria-current', 'page')
    expect(apiKeyTab).toHaveAttribute('href', '/projects/7/api-keys')
    expect(await screen.findByRole('button', { name: /创建 API Key/ })).toBeInTheDocument()
    expect(document.querySelector('.ant-drawer')).not.toBeInTheDocument()
    expect(apiKeysApi.listProjectApiKeys).toHaveBeenCalledWith(11, 7)
  })

  it('shows a permission alert and skips listing keys when read/manage permission is absent', async () => {
    renderPage(['config:read'])

    expect(await screen.findByRole('heading', { name: 'Demo Project' })).toBeInTheDocument()
    expect(screen.getByRole('alert')).toHaveTextContent('当前环境未授予 API Key 查看权限')
    expect(screen.queryByRole('button', { name: /创建 API Key/ })).not.toBeInTheDocument()
    expect(apiKeysApi.listProjectApiKeys).not.toHaveBeenCalled()
  })
})
