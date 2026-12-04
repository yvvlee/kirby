import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import * as membersApi from '@/api/project-members'
import * as projectsApi from '@/api/projects'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import { setLocale } from '@/i18n'
import ProjectSettingsPage from './ProjectSettingsPage'

vi.mock('@/auth/auth-state', () => ({ useAuth: () => ({ user: { id: 1 } }) }))
vi.mock('@/api/projects', () => ({
  deleteProject: vi.fn(),
  getProject: vi.fn(),
  updateProject: vi.fn(),
}))
vi.mock('@/api/project-members', () => ({
  listProjectMembers: vi.fn(),
}))

const environment = { id: 11, project_id: 7, key: 'dev', name: 'Development', enabled: true, version: 1 }
const envValue: EnvironmentContextValue = {
  available: [environment],
  current: environment,
  currentId: 11,
  permissions: ['config:read', 'project:api_key:read'],
  switching: false,
  initialized: true,
  error: null,
  hasPermission: (permission) => ['config:read', 'project:api_key:read'].includes(permission),
  loadAvailable: async () => [environment],
  select: async () => environment,
  resetScope: async () => undefined,
}

function renderPage() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <AntdApp>
      <QueryClientProvider client={client}>
        <EnvironmentContext.Provider value={envValue}>
          <MemoryRouter initialEntries={['/projects/7/settings']}>
            <Routes>
              <Route path="/projects/:projectId/settings" element={<ProjectSettingsPage />} />
            </Routes>
          </MemoryRouter>
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

describe('ProjectSettingsPage', () => {
  afterEach(() => {
    setLocale('zh-CN')
  })

  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(projectsApi.getProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: 'Demo Project', description: 'Old desc', version: 3 },
    } as never)
    vi.mocked(membersApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'alice' } }],
    } as never)
  })

  it('renders project settings form and danger zone for owner and saves updates', async () => {
    vi.mocked(projectsApi.updateProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: 'Updated Project', description: 'New desc', version: 4 },
    } as never)
    const user = userEvent.setup()
    const { container } = renderPage()

    expect(await screen.findByRole('heading', { name: 'Demo Project' })).toBeInTheDocument()
    const settingsTab = screen.getByRole('link', { name: '项目设置' })
    expect(settingsTab).toHaveAttribute('aria-current', 'page')
    expect(settingsTab).toHaveAttribute('href', '/projects/7/settings')

    const panel = container.querySelector('.management-panel') as HTMLElement | null
    expect(panel).not.toBeNull()
    const header = panel!.querySelector('.management-header') as HTMLElement | null
    expect(header).not.toBeNull()
    expect(within(header!).getByRole('heading', { level: 2, name: '项目设置' })).toBeInTheDocument()

    const nameInput = await screen.findByLabelText('项目名称')
    const descInput = screen.getByLabelText('项目描述')
    await waitFor(() => expect(nameInput).toHaveValue('Demo Project'))
    expect(descInput).toHaveValue('Old desc')
    expect(panel!.querySelector('.ant-card')).toBeNull()
    expect(panel!.querySelector('form.settings-form')).not.toBeNull()
    expect(panel!.querySelector('.project-danger-zone')).not.toBeNull()
    expect(panel!.querySelector('.project-danger-zone-copy')).not.toBeNull()
    expect(panel!.querySelector('.project-danger-zone-action')).not.toBeNull()
    expect(within(panel!).getByRole('button', { name: '删除项目' })).toBeInTheDocument()

    await user.clear(nameInput)
    await user.type(nameInput, 'Updated Project')
    await user.clear(descInput)
    await user.type(descInput, 'New desc')
    await user.click(within(panel!).getByRole('button', { name: '保存设置' }))

    await waitFor(() =>
      expect(projectsApi.updateProject).toHaveBeenCalledWith(null, {
        id: 7,
        version: 3,
        name: 'Updated Project',
        description: 'New desc',
      }),
    )
    expect(await screen.findByText('项目已更新')).toBeInTheDocument()
  })

  it('shows inline error alert above settings form when saving project settings fails', async () => {
    vi.mocked(projectsApi.updateProject).mockRejectedValue(new Error('version conflict'))
    const user = userEvent.setup()
    const { container } = renderPage()

    const nameInput = await screen.findByLabelText('项目名称')
    await waitFor(() => expect(nameInput).toHaveValue('Demo Project'))
    await user.click(screen.getByRole('button', { name: '保存设置' }))

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('version conflict')
    expect(alert).toHaveClass('management-alert')
    const panel = container.querySelector('.management-panel')!
    expect(panel).toContainElement(alert)
    expect(panel.querySelector('.ant-card')).toBeNull()
    expect(panel.querySelector('form.settings-form')).not.toBeNull()
  })

  it('shows loading skeleton then warning alert for non-owners inside management panel', async () => {
    let resolveMembers!: (value: unknown) => void
    vi.mocked(membersApi.listProjectMembers).mockReturnValue(
      new Promise((resolve) => {
        resolveMembers = resolve
      }) as never,
    )
    const { container } = renderPage()

    expect(await screen.findByRole('heading', { name: 'Demo Project' })).toBeInTheDocument()
    const panel = container.querySelector('.management-panel')!
    expect(panel.querySelector('.ant-skeleton')).not.toBeNull()
    expect(panel.querySelector('.ant-card')).toBeNull()
    expect(screen.queryByText('只有项目 Owner 可以修改项目设置')).not.toBeInTheDocument()

    resolveMembers({ list: [{ role: 'MAINTAINER', user: { id: 1, username: 'alice' } }] })

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('只有项目 Owner 可以修改项目设置')
    expect(alert).toHaveClass('management-alert')
    expect(panel).toContainElement(alert)
    expect(screen.queryByLabelText('项目名称')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: '删除项目' })).not.toBeInTheDocument()
  })

  it('renders un-nested settings form and full-width danger banner in en-US', async () => {
    setLocale('en-US')
    const { container } = renderPage()

    const panel = container.querySelector('.management-panel')!
    expect(await within(panel as HTMLElement).findByRole('heading', { level: 2, name: 'Project settings' })).toBeInTheDocument()
    expect(await screen.findByLabelText('Project name')).toHaveValue('Demo Project')
    expect(screen.getByLabelText('Project description')).toHaveValue('Old desc')
    expect(screen.getByRole('button', { name: 'Save settings' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 3, name: 'Danger zone' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete project' })).toBeInTheDocument()
    expect(panel.querySelector('.ant-card')).toBeNull()
    expect(panel.querySelector('form.settings-form')).not.toBeNull()
  })
})
