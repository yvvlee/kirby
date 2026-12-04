import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, expect, it, vi } from 'vitest'
import { deleteProject } from '@/api/projects'
import { setLocale } from '@/i18n'
import ProjectDangerZone from './ProjectDangerZone'

vi.mock('@/api/projects', () => ({ deleteProject: vi.fn() }))

afterEach(() => {
  setLocale('zh-CN')
})

it('requires the exact saved name, highlights it, and resets confirmation when reopened', async () => {
  vi.mocked(deleteProject).mockResolvedValue()
  const user = userEvent.setup()
  render(<QueryClientProvider client={new QueryClient()}>
    <MemoryRouter><ProjectDangerZone projectId="7" projectName="Demo" /></MemoryRouter>
  </QueryClientProvider>)
  await user.click(screen.getByRole('button', { name: '删除项目' }))
  const dialog = await screen.findByRole('dialog')
  expect(within(dialog).getByText('Demo', { selector: 'code strong' })).toBeInTheDocument()
  const input = within(dialog).getByRole('textbox', { name: '确认项目名称' })
  expect(input).toHaveAttribute('placeholder', 'Demo')
  const promptId = input.getAttribute('aria-describedby')
  expect(promptId).toBeTruthy()
  expect(document.getElementById(promptId!)).toHaveTextContent('Demo')
  const confirm = within(dialog).getByRole('button', { name: '永久删除' })
  expect(confirm).toBeDisabled()
  await user.type(input, 'demo')
  expect(confirm).toBeDisabled()
  await user.clear(input)
  await user.type(input, 'Demo')
  expect(confirm).toBeEnabled()
  await user.click(within(dialog).getByRole('button', { name: /取\s*消|Cancel/ }))
  await user.click(screen.getByRole('button', { name: '删除项目' }))
  expect(screen.getByRole('button', { name: '永久删除' })).toBeDisabled()
  expect(deleteProject).not.toHaveBeenCalled()
  await user.type(screen.getByRole('textbox', { name: '确认项目名称' }), 'Demo')
  await user.click(screen.getByRole('button', { name: '永久删除' }))
  await waitFor(() => expect(deleteProject).toHaveBeenCalledWith('7'))
})

it('shows an error alert inside the confirmation dialog when deletion fails', async () => {
  vi.mocked(deleteProject).mockRejectedValueOnce(new Error('Project still has active keys'))
  const user = userEvent.setup()
  render(<QueryClientProvider client={new QueryClient()}>
    <MemoryRouter><ProjectDangerZone projectId="7" projectName="Demo" /></MemoryRouter>
  </QueryClientProvider>)
  await user.click(screen.getByRole('button', { name: '删除项目' }))
  const dialog = await screen.findByRole('dialog')
  await user.type(within(dialog).getByRole('textbox', { name: '确认项目名称' }), 'Demo')
  await user.click(within(dialog).getByRole('button', { name: '永久删除' }))
  const alert = await within(dialog).findByRole('alert')
  expect(alert).toHaveTextContent('Project still has active keys')
})

it('renders horizontal danger banner layout and localized en-US copy', async () => {
  setLocale('en-US')
  const user = userEvent.setup()
  const { container } = render(<QueryClientProvider client={new QueryClient()}>
    <MemoryRouter><ProjectDangerZone projectId="7" projectName="Demo" /></MemoryRouter>
  </QueryClientProvider>)

  const section = container.querySelector('section.project-danger-zone')
  expect(section).not.toBeNull()
  expect(section!.querySelector('.project-danger-zone-copy')).not.toBeNull()
  const action = section!.querySelector('.project-danger-zone-action')
  expect(action).not.toBeNull()
  expect(screen.getByRole('heading', { level: 3, name: 'Danger zone' })).toBeInTheDocument()

  await user.click(screen.getByRole('button', { name: 'Delete project' }))
  const dialog = await screen.findByRole('dialog', { name: 'Permanently delete project' })
  expect(within(dialog).getByRole('textbox', { name: 'Confirm project name' })).toBeInTheDocument()
})
