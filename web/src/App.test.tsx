import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

const authApiMocks = vi.hoisted(() => ({
  getRegistrationStatus: vi.fn(),
  register: vi.fn(),
}))

const clientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
}))

vi.mock('@/api/auth', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/auth')>()
  return {
    ...actual,
    getRegistrationStatus: authApiMocks.getRegistrationStatus,
    register: authApiMocks.register,
  }
})

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    default: {
      ...actual.default,
      get: clientMocks.get,
      post: clientMocks.post,
    },
  }
})

const authMocks = vi.hoisted(() => ({
  state: {
    initialized: true,
    authenticated: false,
    busy: false,
    systemAdmin: false,
    user: null as { id: number; username: string; nickname?: string } | null,
    login: vi.fn(),
    logout: vi.fn(),
  },
}))

vi.mock('@/auth/auth-state', () => ({
  useAuth: () => authMocks.state,
}))

vi.mock('@/auth/environment-state', () => ({
  useEnvironment: () => ({
    loadAvailable: vi.fn(),
  }),
}))

import { App as AntdApp } from 'antd'
import { lazy, type ReactElement } from 'react'
import { Route, Routes } from 'react-router-dom'
import AppLayout from './layout/AppLayout'
import SystemLayout from './layout/SystemLayout'
import FormilySmokePage from './spike/FormilySmokePage'
import InvitationPage from './routes/InvitationPage'
import LoginPage from './routes/LoginPage'
import RegisterPage from './routes/RegisterPage'
import { renderWithProviders } from './test/render'

describe('React Formily smoke application', () => {
  it('writes and reads Formily field values', async () => {
    const user = userEvent.setup()
    renderWithProviders(<FormilySmokePage />)

    expect(
      screen.getByRole('heading', { name: 'Kirby React 迁移验证' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: '名称' })).toBeInTheDocument()
    expect(screen.getByRole('spinbutton', { name: '数量' })).toBeInTheDocument()

    await user.type(screen.getByRole('textbox', { name: '名称' }), 'kirby')
    await user.type(screen.getByRole('spinbutton', { name: '数量' }), '3')
    await user.click(screen.getByRole('button', { name: '读取表单值' }))

    expect(screen.getByLabelText('表单值')).toHaveTextContent(
      '{"name":"kirby","count":3}',
    )
  })

  it('applies disabled pattern to Formily fields', async () => {
    const user = userEvent.setup()
    renderWithProviders(<FormilySmokePage />)

    await user.click(screen.getByRole('button', { name: '设为只读' }))

    expect(screen.getByRole('textbox', { name: '名称' })).toBeDisabled()
    expect(screen.getByRole('spinbutton', { name: '数量' })).toBeDisabled()
  })
})

describe('Auth pages layout and status transitions', () => {
  it('shows a checking state on RegisterPage before registration status resolves', async () => {
    let resolveStatus: (allowed: boolean) => void = () => undefined
    authApiMocks.getRegistrationStatus.mockImplementation(
      () => new Promise<boolean>((resolve) => {
        resolveStatus = resolve
      }),
    )

    renderWithProviders(<RegisterPage />, { route: '/register' })

    expect(screen.getByText('正在检查注册状态…')).toBeInTheDocument()
    expect(screen.queryByText('系统暂未开放自行注册')).not.toBeInTheDocument()

    resolveStatus(true)
    expect(await screen.findByRole('button', { name: /注\s*册/ })).toBeInTheDocument()
  })

  it('omits empty footer paragraph on LoginPage when registration is disabled', async () => {
    authApiMocks.getRegistrationStatus.mockResolvedValue(false)
    const { container } = renderWithProviders(<LoginPage />, { route: '/login' })

    await waitFor(() => expect(authApiMocks.getRegistrationStatus).toHaveBeenCalled())
    expect(container.querySelector('.auth-header [data-testid="language-selector"]')).toBeInTheDocument()
    expect(container.querySelector('.auth-footer')).not.toBeInTheDocument()
  })

  it('renders InvitationPage inside .login-panel with aligned LanguageSwitcher and formatted expiry', async () => {
    authApiMocks.getRegistrationStatus.mockResolvedValue(false)
    clientMocks.get.mockResolvedValue({
      data: {
        projectID: '42',
        projectName: 'Billing Service',
        projectDescription: 'Shared billing configurations',
        role: 'MEMBER',
        expiresAt: '2026-06-01T12:00:00.000Z',
      },
    })

    const { container } = renderWithProviders(<InvitationPage />, { route: '/invitations/tok' })

    expect(await screen.findByText(/你将以 .* 身份加入项目 Billing Service。/)).toBeInTheDocument()
    expect(screen.getByText('Shared billing configurations')).toBeInTheDocument()
    expect(screen.queryByText(/项目 42/)).not.toBeInTheDocument()
    expect(container.querySelector('.login-panel .auth-header [data-testid="language-selector"]')).toBeInTheDocument()
    expect(screen.queryByText(/2026-06-01T12:00:00/)).not.toBeInTheDocument()
  })
})

describe('Navigation and admin layout consistency', () => {
  it('shows a single unified 系统管理 header button without duplicating it in the user dropdown', async () => {
    authMocks.state.authenticated = true
    authMocks.state.systemAdmin = true
    authMocks.state.user = { id: 1, username: 'admin', nickname: 'Admin' }
    const user = userEvent.setup()

    try {
      renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="/projects" element={<div>Projects view</div>} />
            <Route path="/system" element={<div>System view</div>} />
          </Route>
        </Routes>,
        { route: '/projects' },
      )

      const adminButtons = screen.getAllByRole('button', { name: '系统管理' })
      expect(adminButtons).toHaveLength(1)
      const [adminButton] = adminButtons
      expect(adminButton).toBeDefined()
      expect(screen.queryByText('全局管理')).not.toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: 'Admin' }))
      expect(await screen.findByRole('menuitem', { name: /退\s*出/ })).toBeInTheDocument()
      expect(screen.queryByRole('menuitem', { name: /系统管理|全局管理/ })).not.toBeInTheDocument()

      await user.click(adminButton!)
      expect(await screen.findByText('System view')).toBeInTheDocument()
    } finally {
      authMocks.state.authenticated = false
      authMocks.state.systemAdmin = false
      authMocks.state.user = null
    }
  })

  it('renders SystemLayout as a peer area without a parent Project breadcrumb', async () => {
    authMocks.state.authenticated = true
    authMocks.state.systemAdmin = true
    authMocks.state.user = { id: 1, username: 'admin', nickname: 'Admin' }
    const user = userEvent.setup()

    try {
      const { container } = renderWithProviders(
        <Routes>
          <Route path="/projects" element={<div>Projects view</div>} />
          <Route path="/system" element={<SystemLayout />}>
            <Route path="users" element={<div>Users view</div>} />
          </Route>
        </Routes>,
        { route: '/system/users' },
      )

      expect(screen.getByRole('heading', { name: '系统管理' })).toBeInTheDocument()
      expect(container.querySelector('.page-header-breadcrumbs')).not.toBeInTheDocument()
      expect(screen.queryByRole('link', { name: '项目' })).not.toBeInTheDocument()
      expect(screen.getByRole('link', { name: '用户管理' })).toHaveAttribute('aria-current', 'page')
      expect(screen.getByRole('link', { name: '系统设置' })).toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: '返回项目列表' }))
      expect(await screen.findByText('Projects view')).toBeInTheDocument()
    } finally {
      authMocks.state.authenticated = false
      authMocks.state.systemAdmin = false
      authMocks.state.user = null
    }
  })

  it('shows logout failure via Antd message and navigates to /login', async () => {
    authMocks.state.authenticated = true
    authMocks.state.user = { id: 1, username: 'admin', nickname: 'Admin' }
    authMocks.state.logout.mockRejectedValueOnce(new Error('network down'))
    const user = userEvent.setup()

    try {
      renderWithProviders(
        <AntdApp>
          <Routes>
            <Route element={<AppLayout />}>
              <Route path="/projects" element={<div>Projects view</div>} />
            </Route>
            <Route path="/login" element={<div>Login view</div>} />
          </Routes>
        </AntdApp>,
        { route: '/projects' },
      )

      await user.click(screen.getByRole('button', { name: 'Admin' }))
      await user.click(await screen.findByRole('menuitem', { name: /退\s*出/ }))

      expect(await screen.findByText('Login view')).toBeInTheDocument()
      expect(await screen.findByText(/服务端退出失败/)).toBeInTheDocument()
    } finally {
      authMocks.state.authenticated = false
      authMocks.state.user = null
      authMocks.state.logout.mockReset()
    }
  })

  it('keeps the AppLayout header mounted while a lazy child route suspends', async () => {
    authMocks.state.authenticated = true
    authMocks.state.user = { id: 1, username: 'admin', nickname: 'Admin' }
    let resolveChild: (mod: { default: () => ReactElement }) => void = () => undefined
    const LazyChild = lazy(
      () => new Promise<{ default: () => ReactElement }>((resolve) => {
        resolveChild = resolve
      }),
    )

    try {
      const { container } = renderWithProviders(
        <Routes>
          <Route element={<AppLayout />}>
            <Route path="/projects" element={<LazyChild />} />
          </Route>
        </Routes>,
        { route: '/projects' },
      )

      expect(screen.getByText('Kirby')).toBeInTheDocument()
      expect(container.querySelector('.route-loading')).toBeInTheDocument()

      resolveChild({ default: () => <div>Loaded projects</div> })
      expect(await screen.findByText('Loaded projects')).toBeInTheDocument()
    } finally {
      authMocks.state.authenticated = false
      authMocks.state.user = null
    }
  })
})
