import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp } from 'antd'
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import * as configsApi from '@/api/configs'
import * as enumsApi from '@/api/enums'
import * as modelsApi from '@/api/models'
import * as projectsApi from '@/api/projects'
import { EnvironmentContext, type EnvironmentContextValue } from '@/auth/environment-state'
import ConfigDetailPage from './ConfigDetailPage'

vi.mock('@/components/MonacoEditor/MonacoEditor', () => ({
  default: ({ value = '' }: { value?: string }) => <pre data-testid="monaco-preview">{value}</pre>,
}))

vi.mock('@/api/configs', () => ({
  getConfig: vi.fn(),
  updateConfig: vi.fn(),
  updateConfigValue: vi.fn(),
}))
vi.mock('@/api/projects', () => ({
  getProject: vi.fn(),
}))
vi.mock('@/api/models', () => ({
  listModels: vi.fn(),
}))
vi.mock('@/api/enums', () => ({
  listEnums: vi.fn(),
}))

const devEnv = { id: 11, project_id: 7, key: 'dev', name: 'Development', enabled: true, version: 1 }
const prodEnv = { id: 12, project_id: 7, key: 'prod', name: 'Production', enabled: true, version: 1 }

function makeEnvironmentValue(select = vi.fn(async () => prodEnv)): EnvironmentContextValue {
  return {
    available: [devEnv, prodEnv],
    current: devEnv,
    currentId: 11,
    permissions: ['config:read', 'config:write', 'snapshot:read'],
    switching: false,
    initialized: true,
    error: null,
    hasPermission: (permission) => ['config:read', 'config:write', 'snapshot:read'].includes(permission),
    loadAvailable: async () => [devEnv, prodEnv],
    select,
    resetScope: async () => undefined,
  }
}

function mockViewportWidth(width: number) {
  vi.mocked(window.matchMedia).mockImplementation((query: string): MediaQueryList => {
    const minMatch = /\(min-width:\s*(\d+)px\)/.exec(query)
    const maxMatch = /\(max-width:\s*(\d+)px\)/.exec(query)
    const matches =
      (minMatch ? width >= Number(minMatch[1]) : true) &&
      (maxMatch ? width <= Number(maxMatch[1]) : true)
    return {
      matches,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(() => false),
    }
  })
}

const originalNavigatorDescriptors = {
  platform: Object.getOwnPropertyDescriptor(window.navigator, 'platform'),
  userAgent: Object.getOwnPropertyDescriptor(window.navigator, 'userAgent'),
  maxTouchPoints: Object.getOwnPropertyDescriptor(window.navigator, 'maxTouchPoints'),
  userAgentData: Object.getOwnPropertyDescriptor(window.navigator, 'userAgentData'),
}

function mockNavigatorPlatform(options: {
  platform?: string
  userAgent?: string
  maxTouchPoints?: number
  userAgentData?: { platform?: string } | undefined
}) {
  const entries: Array<[keyof typeof originalNavigatorDescriptors, unknown]> = [
    ['platform', options.platform ?? ''],
    ['userAgent', options.userAgent ?? ''],
    ['maxTouchPoints', options.maxTouchPoints ?? 0],
    ['userAgentData', options.userAgentData],
  ]
  for (const [key, value] of entries) {
    Object.defineProperty(window.navigator, key, {
      configurable: true,
      get: () => value,
    })
  }
}

function restoreNavigatorPlatform() {
  for (const [key, descriptor] of Object.entries(originalNavigatorDescriptors)) {
    if (descriptor) {
      Object.defineProperty(window.navigator, key, descriptor)
    } else {
      delete (window.navigator as unknown as Record<string, unknown>)[key]
    }
  }
}

function renderPage(envValue = makeEnvironmentValue()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <AntdApp>
      <QueryClientProvider client={client}>
        <EnvironmentContext.Provider value={envValue}>
          <MemoryRouter initialEntries={['/projects/7/configs/9']}>
            <Routes>
              <Route path="/projects/:projectId/configs/:configId" element={<ConfigDetailPage />} />
              <Route path="/projects/:projectId/configs" element={<div data-testid="configs-list">Configs List</div>} />
            </Routes>
          </MemoryRouter>
        </EnvironmentContext.Provider>
      </QueryClientProvider>
    </AntdApp>,
  )
}

describe('ConfigDetailPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    vi.mocked(projectsApi.getProject).mockResolvedValue({ project: { id: 7, key: 'Demo', name: 'Demo Project', version: 1 } } as never)
    vi.mocked(modelsApi.listModels).mockResolvedValue({ list: [] } as never)
    vi.mocked(enumsApi.listEnums).mockResolvedValue({ list: [] } as never)
    vi.mocked(configsApi.getConfig).mockResolvedValue({
      config: {
        id: 9,
        key: 'Greeting',
        description: 'Greeting message',
        version: 2,
        type: { base_type: 'STRING' },
        is_array: false,
        value: '"hello"',
      },
      tree: {
        value: {
          key: 'Greeting',
          name: 'Greeting',
          description: '',
          is_array: false,
          type: { base_type: 'STRING' },
        },
        children: [],
      },
    } as never)
  })

  afterEach(() => {
    restoreNavigatorPlatform()
    vi.mocked(window.matchMedia).mockImplementation((query: string): MediaQueryList => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      addListener: vi.fn(),
      removeListener: vi.fn(),
      dispatchEvent: vi.fn(() => false),
    }))
  })

  it('waits for enum resources before rendering the configuration form', async () => {
    let resolveEnums!: (value: unknown) => void
    vi.mocked(enumsApi.listEnums).mockReturnValue(new Promise((resolve) => {
      resolveEnums = resolve
    }) as never)
    const type = { enum_key: 'Mode' }
    vi.mocked(configsApi.getConfig).mockResolvedValue({
      config: {
        id: 9,
        key: 'ModeConfig',
        version: 1,
        type,
        value: '"ON"',
      },
      tree: {
        value: {
          key: 'ModeConfig',
          name: 'ModeConfig',
          type,
        },
        children: [],
      },
    } as never)
    const { container } = renderPage()
    await screen.findByRole('heading', { name: 'ModeConfig', level: 1 })
    expect(container.querySelector('.config-workspace[aria-busy="true"]')).not.toBeNull()
    expect(screen.queryByRole('tab', { name: '配置内容' })).not.toBeInTheDocument()
    resolveEnums({
      list: [{
        id: 1,
        key: 'Mode',
        name: 'Mode',
        values: [{
          label: '开启',
          value: 'ON',
        }],
      }],
    })
    await screen.findByRole('tab', { name: '配置内容' })
    expect(await screen.findByText('开启')).toBeInTheDocument()
  })

  it('renders skeletons while config detail is loading', async () => {
    vi.mocked(configsApi.getConfig).mockReturnValue(new Promise(() => undefined) as never)
    const { container } = render(
      <AntdApp>
        <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
          <EnvironmentContext.Provider value={makeEnvironmentValue()}>
            <MemoryRouter initialEntries={['/projects/7/configs/9']}>
              <Routes>
                <Route path="/projects/:projectId/configs/:configId" element={<ConfigDetailPage />} />
              </Routes>
            </MemoryRouter>
          </EnvironmentContext.Provider>
        </QueryClientProvider>
      </AntdApp>,
    )

    expect(container.querySelectorAll('.ant-skeleton').length).toBeGreaterThan(0)
  })

  it('syncs JSON preview in real time, tracks dirty state, supports Ctrl+S, and guards navigation', async () => {
    vi.mocked(configsApi.updateConfigValue).mockResolvedValue({ config: { id: 9 } } as never)
    const user = userEvent.setup()
    renderPage()

    const preview = await screen.findByTestId('monaco-preview')
    expect(preview).toHaveTextContent('"hello"')
    expect(screen.queryByRole('button', { name: '刷新 JSON 预览' })).not.toBeInTheDocument()

    const input = await screen.findByRole('textbox')
    await user.clear(input)
    await user.type(input, 'updated')

    await waitFor(() => expect(screen.getByTestId('monaco-preview')).toHaveTextContent('"updated"'))
    expect(screen.getByText('有未保存更改')).toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: '模型定义' }))
    const guardDialog = await screen.findByRole('dialog')
    expect(within(guardDialog).getByText(/当前配置有未保存的修改/)).toBeInTheDocument()
    await user.click(within(guardDialog).getByRole('button', { name: /取\s*消/ }))
    expect(screen.getByTestId('monaco-preview')).toBeInTheDocument()

    fireEvent.keyDown(window, { key: 's', ctrlKey: true })
    await waitFor(() => expect(configsApi.updateConfigValue).toHaveBeenCalledWith(11, {
      id: 9,
      version: 2,
      value: '"updated"',
    }))
    await waitFor(() => expect(screen.queryByText('有未保存更改')).not.toBeInTheDocument())
  })

  it('resets discarded form edits and JSON preview when confirming tab switch', async () => {
    const user = userEvent.setup()
    renderPage()

    const input = await screen.findByRole('textbox')
    await user.clear(input)
    await user.type(input, 'discard-me')
    await waitFor(() => expect(screen.getByTestId('monaco-preview')).toHaveTextContent('"discard-me"'))

    await user.click(screen.getByRole('tab', { name: '模型定义' }))
    const guardDialog = await screen.findByRole('dialog')
    await user.click(within(guardDialog).getByRole('button', { name: '继续离开' }))
    await waitFor(() => expect(screen.getByRole('tab', { name: /模型定义/ })).toHaveAttribute('aria-selected', 'true'))

    await user.click(screen.getByRole('tab', { name: /配置内容/ }))
    expect(await screen.findByRole('textbox')).toHaveValue('hello')
    expect(screen.getByTestId('monaco-preview')).toHaveTextContent('"hello"')
    expect(screen.queryByText('有未保存更改')).not.toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: '枚举定义' }))
    expect(await screen.findByRole('region', { name: '枚举定义' })).toBeInTheDocument()
    expect(screen.queryByText('枚举值用于限制配置字段的可选范围。')).not.toBeInTheDocument()
  })

  it('displays definition modal errors inside the modal, keeps EnvironmentTag, and renders no environment selector', async () => {
    vi.mocked(configsApi.updateConfig).mockRejectedValue(new Error('definition failed'))
    const user = userEvent.setup()
    renderPage()

    expect(await screen.findByText('Development')).toBeInTheDocument()
    expect(screen.queryByRole('combobox', { name: '项目环境' })).not.toBeInTheDocument()
    expect(screen.queryByText('切换环境')).not.toBeInTheDocument()

    await user.click(await screen.findByRole('button', { name: '修改配置定义' }))
    const dialog = await screen.findByRole('dialog', { name: '修改配置定义' })
    expect(within(dialog).getByRole('switch')).toHaveAttribute('aria-checked', 'false')
    await user.click(within(dialog).getByRole('button', { name: /确\s*定|OK/i }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('definition failed')
    await user.click(within(dialog).getByRole('button', { name: /取\s*消|Cancel/i }))
  })

  it('definition modal Switch reflects isArray true accurately', async () => {
    vi.mocked(configsApi.getConfig).mockResolvedValue({
      config: {
        id: 9,
        key: 'Tags',
        description: 'Tag list',
        version: 3,
        type: { base_type: 'STRING' },
        is_array: true,
        value: '["a"]',
      },
      tree: {
        value: {
          key: 'Tags',
          name: 'Tags',
          description: '',
          is_array: true,
          type: { base_type: 'STRING' },
        },
        children: [],
      },
    } as never)
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: '修改配置定义' }))
    const dialog = await screen.findByRole('dialog', { name: '修改配置定义' })
    expect(within(dialog).getByRole('switch')).toHaveAttribute('aria-checked', 'true')
  })

  it('renders all 4 basic-info metadata fields in a single row on desktop viewports', async () => {
    mockViewportWidth(1280)
    vi.mocked(configsApi.getConfig).mockResolvedValue({
      config: {
        id: 9,
        key: 'Greeting',
        description: 'Greeting message',
        version: 2,
        updatedAt: '2026-12-04T03:29:20Z',
        type: { base_type: 'STRING' },
        is_array: false,
        value: '"hello"',
      },
      tree: {
        value: {
          key: 'Greeting',
          name: 'Greeting',
          description: '',
          is_array: false,
          type: { base_type: 'STRING' },
        },
        children: [],
      },
    } as never)

    const { container } = renderPage()
    const meta = await waitFor(() => {
      const element = container.querySelector('.config-summary-meta')
      expect(element).not.toBeNull()
      return element!
    })

    const rows = meta.querySelectorAll('tbody tr.ant-descriptions-row')
    expect(rows).toHaveLength(1)
    const row = rows.item(0)
    if (!row) throw new Error('Expected single descriptions row')
    const labels = Array.from(row.querySelectorAll('.ant-descriptions-item-label')).map((el) => el.textContent?.trim())
    const contents = Array.from(row.querySelectorAll('.ant-descriptions-item-content')).map((el) => el.textContent?.trim())
    expect(labels).toEqual(['数据类型', '数组', '更新时间', '版本'])
    expect(contents[0]).toBe('字符串')
    expect(contents[1]).toBe('否')
    expect(contents[2]).toMatch(/2026-12-04/)
    expect(contents[3]).toBe('2')
  })

  it('stacks basic-info metadata fields responsively on narrow mobile viewports', async () => {
    mockViewportWidth(375)
    const { container } = renderPage()
    const meta = await waitFor(() => {
      const element = container.querySelector('.config-summary-meta')
      expect(element).not.toBeNull()
      return element!
    })

    expect(meta.querySelectorAll('tbody tr.ant-descriptions-row')).toHaveLength(4)
  })

  it('shows macOS shortcut tooltip on save button hover without inline shortcut text', async () => {
    mockNavigatorPlatform({
      userAgentData: { platform: 'macOS' },
      platform: 'MacIntel',
      userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
      maxTouchPoints: 0,
    })
    const user = userEvent.setup()
    renderPage()

    const saveButton = await screen.findByRole('button', { name: /保存配置内容/ })
    expect(saveButton).toHaveAttribute('aria-keyshortcuts', 'Meta+S')
    expect(screen.queryByText('⌘S')).not.toBeInTheDocument()
    expect(screen.queryByText('Ctrl+S')).not.toBeInTheDocument()

    await user.hover(saveButton)
    expect(await screen.findByRole('tooltip')).toHaveTextContent('⌘S')
  })

  it('shows Ctrl+S shortcut tooltip on Windows and Linux desktop hover without inline shortcut text', async () => {
    mockNavigatorPlatform({
      userAgentData: { platform: 'Windows' },
      platform: 'Win32',
      userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
      maxTouchPoints: 0,
    })
    const user = userEvent.setup()
    const firstRender = renderPage()

    const winSaveButton = await screen.findByRole('button', { name: /保存配置内容/ })
    expect(winSaveButton).toHaveAttribute('aria-keyshortcuts', 'Control+S')
    expect(screen.queryByText('Ctrl+S')).not.toBeInTheDocument()

    await user.hover(winSaveButton)
    expect(await screen.findByRole('tooltip')).toHaveTextContent('Ctrl+S')
    firstRender.unmount()

    mockNavigatorPlatform({
      userAgentData: { platform: 'Linux' },
      platform: 'Linux x86_64',
      userAgent: 'Mozilla/5.0 (X11; Linux x86_64)',
      maxTouchPoints: 0,
    })
    renderPage()

    const linuxSaveButton = await screen.findByRole('button', { name: /保存配置内容/ })
    expect(linuxSaveButton).toHaveAttribute('aria-keyshortcuts', 'Control+S')
    expect(screen.queryByText('Ctrl+S')).not.toBeInTheDocument()

    await user.hover(linuxSaveButton)
    expect(await screen.findByRole('tooltip')).toHaveTextContent('Ctrl+S')
  })

  it('omits shortcut tooltip and aria-keyshortcuts on unsupported mobile/unknown OS', async () => {
    mockNavigatorPlatform({
      platform: 'Linux armv8l',
      userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 8)',
      maxTouchPoints: 5,
    })
    const user = userEvent.setup()
    renderPage()

    const saveButton = await screen.findByRole('button', { name: /保存配置内容/ })
    expect(saveButton).not.toHaveAttribute('aria-keyshortcuts')

    await user.hover(saveButton)
    await new Promise((resolve) => setTimeout(resolve, 150))
    expect(screen.queryByRole('tooltip')).not.toBeInTheDocument()
    expect(screen.queryByText('⌘S')).not.toBeInTheDocument()
    expect(screen.queryByText('Ctrl+S')).not.toBeInTheDocument()
  })

  it('supports Cmd+S keyboard save on macOS', async () => {
    vi.mocked(configsApi.updateConfigValue).mockResolvedValue({ config: { id: 9 } } as never)
    mockNavigatorPlatform({
      userAgentData: { platform: 'macOS' },
      platform: 'MacIntel',
      userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
      maxTouchPoints: 0,
    })
    renderPage()

    await screen.findByRole('button', { name: /保存配置内容/ })
    fireEvent.keyDown(window, { key: 's', metaKey: true })

    await waitFor(() => expect(configsApi.updateConfigValue).toHaveBeenCalledWith(11, {
      id: 9,
      version: 2,
      value: '"hello"',
    }))
  })
})
