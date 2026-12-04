import { App as AntdApp } from 'antd'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { getProject } from '@/api/projects'
import * as members from '@/api/project-members'
import * as invitations from '@/api/project-invitations'
import { getRegistrationStatus } from '@/api/auth'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import { setLocale } from '@/i18n'
import ProjectMembersPage from './ProjectMembersPage'

vi.mock('@/auth/auth-state', () => ({ useAuth: () => ({ user: { id: 1 } }) }))
vi.mock('@/api/projects', () => ({ getProject: vi.fn() }))
vi.mock('@/api/auth', () => ({ getRegistrationStatus: vi.fn() }))
vi.mock('@/api/project-members', () => ({
  listProjectMembers: vi.fn(),
  searchProjectUsers: vi.fn(),
  addProjectMember: vi.fn(),
  updateProjectMemberRole: vi.fn(),
  removeProjectMember: vi.fn(),
}))
vi.mock('@/api/project-invitations', () => ({
  createProjectInvitation: vi.fn(),
  revokeProjectInvitation: vi.fn(),
}))

const environment = { id: 11, project_id: 7, key: 'dev', name: 'Development', enabled: true, version: 1 }

function createEnvironmentValue(permissions: string[] = ['project:api_key:read']): EnvironmentContextValue {
  return {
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
}

function renderPage(permissions: string[] = ['project:api_key:read']) {
  const client = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  })
  render(<AntdApp>
    <QueryClientProvider client={client}>
      <EnvironmentContext.Provider value={createEnvironmentValue(permissions)}>
        <MemoryRouter initialEntries={['/projects/7/members']}>
          <Routes><Route path="/projects/:projectId/members" element={<ProjectMembersPage />} /></Routes>
        </MemoryRouter>
      </EnvironmentContext.Provider>
    </QueryClientProvider>
  </AntdApp>)
}

function membership(role: string) {
  vi.mocked(members.listProjectMembers).mockResolvedValue({
    list: [{
      role,
      user: {
        id: 1,
        username: 'alice',
        nickname: 'Alice',
        is_system_admin: false,
        version: 0,
      },
    }],
  })
}

afterEach(() => {
  setLocale('zh-CN')
})

beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(getProject).mockResolvedValue({ project: { id: 7, key: 'Demo', name: '示例项目' } } as never)
  membership('OWNER')
  vi.mocked(members.searchProjectUsers).mockResolvedValue({ list: [] })
  vi.mocked(getRegistrationStatus).mockResolvedValue(false)
})

it('allows existing-user invitations but hides link generation while registration is closed', async () => {
  renderPage()
  await screen.findByRole('button', { name: '添加成员' })
  expect(screen.queryByRole('button', { name: '生成邀请链接' })).not.toBeInTheDocument()
})

it('does not expose member management to a Guest even when registration is enabled', async () => {
  membership('GUEST')
  vi.mocked(getRegistrationStatus).mockResolvedValue(true)
  renderPage([])
  await screen.findByText('Alice')
  expect(screen.queryByRole('button', { name: '添加成员' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: '生成邀请链接' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: '移除' })).not.toBeInTheDocument()
  const tabLabels = Array.from(document.querySelectorAll('.page-header-tab')).map((node) => node.textContent?.trim())
  expect(tabLabels).toEqual(['配置'])
})

it('generates a link without adding a member and supports revocation', async () => {
  vi.mocked(getRegistrationStatus).mockResolvedValue(true)
  vi.mocked(invitations.createProjectInvitation).mockResolvedValue({
    token: 'single-use-token',
    project_id: 7,
    role: 'GUEST',
    expires_at: '2026-11-19T12:00:00Z',
  })
  vi.mocked(invitations.revokeProjectInvitation).mockResolvedValue()
  const user = userEvent.setup()
  renderPage()
  await user.click(await screen.findByRole('button', { name: '生成邀请链接' }))
  await screen.findByText(/\/invitations\/single-use-token/)
  expect(invitations.createProjectInvitation).toHaveBeenCalledWith('7', 'GUEST')
  expect(members.addProjectMember).not.toHaveBeenCalled()
  await user.click(screen.getByRole('button', { name: '撤销链接' }))
  await waitFor(() => expect(screen.queryByRole('button', { name: '撤销链接' })).not.toBeInTheDocument())
  expect(invitations.revokeProjectInvitation).toHaveBeenCalledWith('single-use-token')
})

it('loads users initially and searches from the same selector', async () => {
  const user = userEvent.setup()
  renderPage()
  const picker = await screen.findByRole('combobox', { name: '选择已有用户' })
  await waitFor(() => expect(members.searchProjectUsers).toHaveBeenCalledWith('7', ''))
  expect(await screen.findByRole('heading', { name: '示例项目' })).toBeInTheDocument()
  expect(screen.getByRole('link', { name: '配置' })).toHaveAttribute('href', '/projects/7/configs')
  expect(screen.getByRole('link', { name: '项目成员' })).toHaveAttribute('aria-current', 'page')
  const tabLabels = Array.from(document.querySelectorAll('.page-header-tab')).map((node) => node.textContent?.trim())
  expect(tabLabels).toEqual(['配置', '项目成员', '环境权限', '环境管理', 'API Key', '项目设置'])
  await user.type(picker, 'alice@example.com')
  await waitFor(() => expect(members.searchProjectUsers).toHaveBeenLastCalledWith('7', 'alice@example.com'))
})

it('shows success feedback and renders remove action as a link button', async () => {
  vi.mocked(members.searchProjectUsers).mockResolvedValue({
    list: [{ id: 2, username: 'bob', nickname: 'Bob', email: 'bob@example.com', is_system_admin: false, version: 0 }],
  })
  vi.mocked(members.addProjectMember).mockResolvedValue({} as never)
  const user = userEvent.setup()
  renderPage()
  const removeBtn = await screen.findByRole('button', { name: '移除' })
  expect(removeBtn).toHaveClass('ant-btn-link', 'ant-btn-dangerous')
  expect(document.querySelector('form.member-add-form')).toBeInTheDocument()
  expect(screen.getAllByRole('combobox', { name: '角色' }).length).toBeGreaterThanOrEqual(2)
  const picker = screen.getByRole('combobox', { name: '选择已有用户' })
  await user.click(picker)
  await user.click(await screen.findByText(/Bob \(@bob\)/))
  await user.click(screen.getByRole('button', { name: '添加成员' }))
  await waitFor(() => expect(members.addProjectMember).toHaveBeenCalledWith('7', 2, 'GUEST'))
  expect(await screen.findByText('成员已添加')).toBeInTheDocument()
})

it('renders aligned member form, invite card, and table columns in en-US without inline margin', async () => {
  setLocale('en-US')
  vi.mocked(getRegistrationStatus).mockResolvedValue(true)
  renderPage()

  expect(await screen.findByLabelText('Add user')).toBeInTheDocument()
  expect(screen.getByRole('combobox', { name: 'Select an existing user' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Add member' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Create invitation link' })).toBeInTheDocument()
  expect(screen.getByText('Current environment:')).toBeInTheDocument()

  expect(screen.getByRole('columnheader', { name: 'Nickname' })).toBeInTheDocument()
  expect(screen.getByRole('columnheader', { name: 'Username' })).toBeInTheDocument()
  expect(screen.getByRole('columnheader', { name: 'Role' })).toBeInTheDocument()
  expect(screen.getByRole('columnheader', { name: 'Actions' })).toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Remove' })).toBeInTheDocument()

  const addForm = document.querySelector('form.member-add-form') as HTMLElement | null
  expect(addForm).not.toBeNull()
  expect(addForm!.querySelector('.member-user-item')).not.toBeNull()
  expect(addForm!.querySelector('.member-role-item')).not.toBeNull()

  const invitePanel = document.querySelector('.member-invite-panel') as HTMLElement | null
  expect(invitePanel).not.toBeNull()
  expect(invitePanel!.style.marginBlock).toBe('')
  expect(invitePanel!.querySelector('.member-invite-role-select')).not.toBeNull()
  expect(document.querySelector('.member-table-role-select')).not.toBeNull()
  expect(document.querySelector('.table-actions')).not.toBeNull()
})
