import { App as AntdApp } from 'antd'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import client from '@/api/client'
import * as envPermApi from '@/api/environment-permissions'
import * as envApi from '@/api/environments'
import * as memberApi from '@/api/project-members'
import * as projectApi from '@/api/projects'
import * as userApi from '@/api/users'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import { setLocale } from '@/i18n'
import EnvironmentPermissionsPage from './EnvironmentPermissionsPage'
import EnvironmentsPage from './EnvironmentsPage'
import SystemSettingsPage from './SystemSettingsPage'
import UsersPage from './UsersPage'

vi.mock('@/auth/auth-state', () => ({
  useAuth: () => ({
    user: { id: 1, username: 'admin', nickname: 'Admin' },
    systemAdmin: true,
  }),
}))

vi.mock('@/api/client', () => ({
  default: {
    get: vi.fn(),
    put: vi.fn(),
  },
}))

vi.mock('@/api/users', () => ({
  listUsers: vi.fn(),
  createUser: vi.fn(),
  updateUser: vi.fn(),
  updateUserPassword: vi.fn(),
  updateUserStatus: vi.fn(),
}))

vi.mock('@/api/environments', () => ({
  createEnvironment: vi.fn(),
  updateEnvironment: vi.fn(),
}))

vi.mock('@/api/environment-permissions', () => ({
  getEnvironmentPermissionMatrix: vi.fn(),
  updateEnvironmentPermissionMatrix: vi.fn(),
}))

vi.mock('@/api/project-members', () => ({
  listProjectMembers: vi.fn(),
}))

vi.mock('@/api/projects', () => ({
  getProject: vi.fn(),
  listProjects: vi.fn(),
}))

function createEnvContext(overrides: Partial<EnvironmentContextValue> = {}): EnvironmentContextValue {
  const env = { id: 11, project_id: 7, key: 'prod', name: 'Production', enabled: true, version: 1 }
  return {
    available: [env],
    current: env,
    currentId: 11,
    permissions: [],
    switching: false,
    initialized: true,
    error: null,
    hasPermission: () => false,
    loadAvailable: vi.fn().mockResolvedValue([env]),
    select: vi.fn().mockResolvedValue(env),
    resetScope: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  }
}

function renderApp(ui: React.ReactNode, route = '/', envValue = createEnvContext()) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <AntdApp>
      <QueryClientProvider client={queryClient}>
        <EnvironmentContext.Provider value={envValue}>
          <MemoryRouter initialEntries={[route]}>{ui}</MemoryRouter>
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

afterEach(() => {
  setLocale('zh-CN')
})

beforeEach(() => {
  vi.clearAllMocks()
})

describe('System and project management pages', () => {
  it('UsersPage renders a single ID column and shows modal errors inside the dialog', async () => {
    vi.mocked(userApi.listUsers).mockResolvedValue({
      list: [{ id: 1, username: 'alice', nickname: 'Alice', is_system_admin: false, enabled: true, version: 1 }],
    })
    vi.mocked(userApi.createUser).mockRejectedValueOnce(new Error('Username already exists'))
    const user = userEvent.setup()

    renderApp(<UsersPage />)

    const headers = await screen.findAllByRole('columnheader', { name: 'ID' })
    expect(headers).toHaveLength(1)

    await user.click(screen.getByRole('button', { name: '新建用户' }))
    const dialog = await screen.findByRole('dialog', { name: '新建用户' })
    await user.type(within(dialog).getByLabelText('用户名'), 'bob')
    await user.type(within(dialog).getByLabelText('昵称'), 'Bob')
    await user.type(within(dialog).getByLabelText('邮箱'), 'bob@example.com')
    await user.type(within(dialog).getByLabelText('初始密码'), 'Password123')
    await user.click(within(dialog).getByRole('button', { name: /确\s*定|OK/ }))

    const modalAlert = await within(dialog).findByRole('alert')
    expect(modalAlert).toHaveTextContent('Username already exists')
  })

  it('UsersPage Edit modal Switch reflects is_system_admin true and false accurately', async () => {
    vi.mocked(userApi.listUsers).mockResolvedValue({
      list: [
        { id: 1, username: 'alice', nickname: 'Alice', is_system_admin: true, enabled: true, version: 1 },
        { id: 2, username: 'bob', nickname: 'Bob', is_system_admin: false, enabled: true, version: 1 },
      ],
    })
    const user = userEvent.setup()

    renderApp(<UsersPage />)

    const [firstEdit, secondEdit] = await screen.findAllByRole('button', { name: '编辑' })
    if (!firstEdit || !secondEdit) throw new Error('Expected two edit buttons')
    await user.click(firstEdit)
    const adminDialog = await screen.findByRole('dialog', { name: '编辑用户' })
    expect(within(adminDialog).getByRole('switch')).toHaveAttribute('aria-checked', 'true')
    await user.click(within(adminDialog).getByRole('button', { name: /取\s*消|Cancel/ }))

    await user.click(secondEdit)
    const regularDialog = await screen.findByRole('dialog', { name: '编辑用户' })
    expect(within(regularDialog).getByRole('switch')).toHaveAttribute('aria-checked', 'false')
  })

  it('EnvironmentsPage uses catalog-page layout, unified tabs, and shows modal errors inside the dialog', async () => {
    vi.mocked(memberApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'admin', nickname: 'Admin', is_system_admin: true, version: 1 } }],
    })
    vi.mocked(projectApi.getProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: '示例项目', version: 1 },
    } as never)
    vi.mocked(envApi.createEnvironment).mockRejectedValueOnce(new Error('Duplicate environment key'))
    const user = userEvent.setup()

    const { container } = renderApp(
      <Routes>
        <Route path="/projects/:projectId/environments" element={<EnvironmentsPage />} />
      </Routes>,
      '/projects/7/environments',
    )

    expect(container.querySelector('.catalog-page')).toBeInTheDocument()
    expect(container.querySelector('.management-panel')).not.toBeInTheDocument()
    expect(await screen.findByRole('heading', { name: '示例项目' })).toBeInTheDocument()
    expect(screen.queryByText('环境属于当前项目，用于隔离配置数据和 API Key。')).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: '环境管理' })).toHaveAttribute('aria-current', 'page')
    const tabLabels = Array.from(document.querySelectorAll('.page-header-tab')).map((node) => node.textContent?.trim())
    expect(tabLabels).toEqual(['配置', '项目成员', '环境权限', '环境管理', '项目设置'])

    await user.click(await screen.findByRole('button', { name: '新建环境' }))
    const dialog = await screen.findByRole('dialog', { name: '新建环境' })
    await user.type(within(dialog).getByLabelText('环境标识'), 'staging')
    await user.type(within(dialog).getByLabelText('名称'), 'Staging')
    await user.click(within(dialog).getByRole('button', { name: '保 存' }))

    const modalAlert = await within(dialog).findByRole('alert')
    expect(modalAlert).toHaveTextContent('Duplicate environment key')
  })

  it('EnvironmentsPage Edit modal Switch reflects enabled true/false and submits accurately', async () => {
    const prod = { id: 11, project_id: 7, key: 'prod', name: 'Production', description: 'Prod env', enabled: true, version: 1 }
    const staging = { id: 12, project_id: 7, key: 'staging', name: 'Staging', description: 'Staging env', enabled: false, version: 2 }
    vi.mocked(memberApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'admin', nickname: 'Admin', is_system_admin: true, version: 1 } }],
    })
    vi.mocked(projectApi.getProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: '示例项目', version: 1 },
    } as never)
    vi.mocked(envApi.updateEnvironment).mockResolvedValue(prod)
    const user = userEvent.setup()

    renderApp(
      <Routes>
        <Route path="/projects/:projectId/environments" element={<EnvironmentsPage />} />
      </Routes>,
      '/projects/7/environments',
      createEnvContext({ available: [prod, staging], current: prod, currentId: 11 }),
    )

    const [firstEdit, secondEdit] = await screen.findAllByRole('button', { name: '编辑' })
    if (!firstEdit || !secondEdit) throw new Error('Expected two edit buttons')
    await user.click(firstEdit)
    const enabledDialog = await screen.findByRole('dialog', { name: '编辑环境' })
    const enabledSwitch = within(enabledDialog).getByRole('switch')
    expect(enabledSwitch).toHaveAttribute('aria-checked', 'true')

    await user.click(within(enabledDialog).getByRole('button', { name: '保 存' }))
    await waitFor(() => expect(envApi.updateEnvironment).toHaveBeenCalledWith(11, expect.objectContaining({
      project_id: 7,
      key: 'prod',
      name: 'Production',
      enabled: true,
      version: 1,
    })))

    await user.click(secondEdit)
    const disabledDialog = await screen.findByRole('dialog', { name: '编辑环境' })
    const disabledSwitch = within(disabledDialog).getByRole('switch')
    expect(disabledSwitch).toHaveAttribute('aria-checked', 'false')

    await user.click(disabledSwitch)
    expect(disabledSwitch).toHaveAttribute('aria-checked', 'true')
    await user.click(within(disabledDialog).getByRole('button', { name: '保 存' }))
    await waitFor(() => expect(envApi.updateEnvironment).toHaveBeenCalledWith(12, expect.objectContaining({
      project_id: 7,
      key: 'staging',
      name: 'Staging',
      enabled: true,
      version: 2,
    })))
  })

  it('EnvironmentsPage keeps disabled 配置 and 环境权限 tabs in unified order when no environments exist', async () => {
    vi.mocked(memberApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'admin', nickname: 'Admin', is_system_admin: true, version: 1 } }],
    })
    vi.mocked(projectApi.getProject).mockResolvedValue({
      project: { id: 7, key: 'Demo', name: '空白项目', version: 1 },
    } as never)

    renderApp(
      <Routes>
        <Route path="/projects/:projectId/environments" element={<EnvironmentsPage />} />
      </Routes>,
      '/projects/7/environments',
      createEnvContext({ available: [], current: null, currentId: null }),
    )

    expect(await screen.findByRole('heading', { name: '空白项目' })).toBeInTheDocument()
    const tabLabels = Array.from(document.querySelectorAll('.page-header-tab')).map((node) => node.textContent?.trim())
    expect(tabLabels).toEqual(['配置', '项目成员', '环境权限', '环境管理', '项目设置'])
    expect(screen.getByText('配置')).toHaveAttribute('aria-disabled', 'true')
    expect(screen.getByText('环境权限')).toHaveAttribute('aria-disabled', 'true')
  })

  it('EnvironmentPermissionsPage uses unified header and tabs without dead-end link or permanent saved text', async () => {
    vi.mocked(memberApi.listProjectMembers).mockResolvedValue({
      list: [{ role: 'OWNER', user: { id: 1, username: 'admin', nickname: 'Admin', is_system_admin: true, version: 1 } }],
    })
    vi.mocked(projectApi.getProject).mockResolvedValue({ project: { id: 7, key: 'Demo', name: '示例项目' } } as never)
    vi.mocked(envPermApi.getEnvironmentPermissionMatrix).mockResolvedValue({
      roles: [{ role: 'OWNER', permissions: ['READ', 'WRITE', 'PUBLISH', 'API_KEY_MANAGE'] }],
    } as never)
    vi.mocked(envPermApi.updateEnvironmentPermissionMatrix).mockResolvedValue({ roles: [] } as never)
    const user = userEvent.setup()

    renderApp(
      <Routes>
        <Route path="/projects/:projectId/environments/:environmentId/permissions" element={<EnvironmentPermissionsPage />} />
      </Routes>,
      '/projects/7/environments/11/permissions',
    )

    await waitFor(() => expect(screen.getAllByText('Production').length).toBeGreaterThanOrEqual(2))
    expect(await screen.findByRole('heading', { name: '示例项目' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '配置' })).toHaveAttribute('href', '/projects/7/configs')
    expect(screen.getByRole('link', { name: '环境权限' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByText('Owner 始终拥有所有权限。更改仅影响当前环境。')).toBeInTheDocument()
    expect(screen.queryByText(/项目 7/)).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: '保存权限' }))
    await waitFor(() => expect(envPermApi.updateEnvironmentPermissionMatrix).toHaveBeenCalled())
    expect(await screen.findByText('权限已保存')).toBeInTheDocument()
  })

  it('SystemSettingsPage renders directly inside management-panel without nested card and uses toast feedback', async () => {
    vi.mocked(client.get).mockResolvedValue({ data: { allow_self_registration: false } })
    vi.mocked(client.put).mockResolvedValue({ data: { allow_self_registration: true } })
    const user = userEvent.setup()

    const { container } = renderApp(<SystemSettingsPage />)

    const panel = container.querySelector('.management-panel') as HTMLElement | null
    expect(panel).not.toBeNull()
    expect(panel!.querySelector('.ant-card')).toBeNull()
    expect(panel!.querySelector('form.settings-form')).not.toBeNull()

    const toggle = await screen.findByRole('switch', { name: '允许自行注册' })
    await waitFor(() => expect(toggle).toBeEnabled())
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    await user.click(toggle)
    await user.click(screen.getByRole('button', { name: '保存设置' }))

    await waitFor(() => expect(client.put).toHaveBeenCalledWith('/admin/system-settings', {
      allow_self_registration: true,
    }))
    expect(screen.queryByRole('status')).not.toBeInTheDocument()
    expect(await screen.findByText('设置已保存')).toBeInTheDocument()
  })

  it('SystemSettingsPage renders localized en-US labels cleanly without nested card', async () => {
    setLocale('en-US')
    vi.mocked(client.get).mockResolvedValue({ data: { allow_self_registration: true } })

    const { container } = renderApp(<SystemSettingsPage />)

    expect(await screen.findByRole('heading', { level: 2, name: 'System settings' })).toBeInTheDocument()
    const toggle = await screen.findByRole('switch', {
      name: 'Allow self-registration',
      checked: true,
    })
    expect(toggle).toHaveAttribute('aria-checked', 'true')
    expect(screen.getByRole('button', { name: 'Save settings' })).toBeEnabled()
    const panel = container.querySelector('.management-panel')!
    expect(panel.querySelector('.ant-card')).toBeNull()
    expect(panel.querySelector('form.settings-form')).not.toBeNull()
  })
})
