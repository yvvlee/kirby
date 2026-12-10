import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { describe, expect, it, vi } from 'vitest'

const monaco = vi.hoisted(() => {
  const subscription = { dispose: vi.fn() }
  const contentListener = vi.fn()
  const model = {
    dispose: vi.fn(),
    setValue: vi.fn(),
  }
  const editorInstance = {
    dispose: vi.fn(),
    getModel: vi.fn(() => model),
    getValue: vi.fn(() => 'initial'),
    onDidChangeModelContent: vi.fn((listener?: () => void) => {
      if (listener) contentListener.mockImplementation(listener)
      return subscription
    }),
    setValue: vi.fn(),
    updateOptions: vi.fn(),
  }
  const diffInstance = {
    dispose: vi.fn(),
    setModel: vi.fn(),
  }
  const create = vi.fn<
    (container: HTMLElement, options: unknown) => typeof editorInstance
  >(() => editorInstance)
  const createDiffEditor = vi.fn<
    (container: HTMLElement, options: unknown) => typeof diffInstance
  >(() => diffInstance)
  const createModel = vi.fn(() => ({ ...model, dispose: vi.fn(), setValue: vi.fn() }))
  return {
    subscription,
    model,
    editorInstance,
    diffInstance,
    create,
    createDiffEditor,
    createModel,
    setModelLanguage: vi.fn(),
    api: {
      editor: {
        create,
        createDiffEditor,
        createModel,
      },
    },
    contentListener,
  }
})

vi.mock('monaco-editor/editor/editor.api', () => ({
  editor: {
    create: monaco.create,
    createDiffEditor: monaco.createDiffEditor,
    createModel: monaco.createModel,
    setModelLanguage: monaco.setModelLanguage,
  },
}))
vi.mock('monaco-editor/language/json/monaco.contribution', () => ({}))
vi.mock('./MonacoEditor/monaco-runtime', () => ({
  loadMonaco: vi.fn(() => Promise.resolve(monaco.api)),
}))
vi.mock('./MonacoEditor/monaco-environment', () => ({
  configureMonacoWorkers: vi.fn(),
}))

import DataTypeSelector from './DataTypeSelector/DataTypeSelector'
import { buildDataTypeGroups } from './DataTypeSelector/data-type-groups'
import DiffEditor from './DiffEditor/DiffEditor'
import EnvironmentTag from './EnvironmentTag/EnvironmentTag'
import { environmentTagStyle } from './EnvironmentTag/environment-tag-style'
import MonacoEditor from './MonacoEditor/MonacoEditor'
import PageHeader from './PageHeader/PageHeader'
import LanguageSwitcher from '@/i18n/LanguageSwitcher'
import { setLocale } from '@/i18n'
import { formatDateTime } from '@/utils/format-time'
import { MemoryRouter } from 'react-router-dom'
import { loadMonaco } from './MonacoEditor/monaco-runtime'

describe('shared editor lifecycle', () => {
  it('disposes Monaco instances and subscriptions in Strict Mode', async () => {
    const rendered = render(
      <StrictMode>
        <MonacoEditor value="initial" />
        <DiffEditor leftValue={{ value: 1 }} rightValue={{ value: 2 }} />
      </StrictMode>,
    )

    await waitFor(() => expect(monaco.create).toHaveBeenCalledTimes(1))
    await waitFor(() => expect(monaco.createDiffEditor).toHaveBeenCalledTimes(1))

    rendered.unmount()

    expect(monaco.create).toHaveBeenCalledTimes(1)
    expect(monaco.createDiffEditor).toHaveBeenCalledTimes(1)
    expect(monaco.subscription.dispose).toHaveBeenCalledTimes(1)
    expect(monaco.editorInstance.dispose).toHaveBeenCalledTimes(1)
    expect(monaco.model.dispose).toHaveBeenCalledTimes(1)
    expect(monaco.diffInstance.dispose).toHaveBeenCalledTimes(1)
    const createdModels = monaco.createModel.mock.results.map((result) => result.value)
    expect(createdModels).toHaveLength(2)
    createdModels.forEach((model) => expect(model.dispose).toHaveBeenCalled())
  })

  it('recreates Monaco in the selected locale without losing current input', async () => {
    setLocale('zh-CN')
    const rendered = render(
      <>
        <LanguageSwitcher />
        <MonacoEditor value="initial" onChange={() => undefined} />
      </>,
    )
    await waitFor(() => expect(monaco.create).toHaveBeenCalled())

    monaco.editorInstance.getValue.mockReturnValue('edited text')
    monaco.contentListener()
    setLocale('en-US')

    await waitFor(() => expect(monaco.create.mock.calls.at(-1)?.[1]).toMatchObject({
      value: 'edited text',
    }))
    rendered.unmount()
    setLocale('zh-CN')
  })

  it('ignores stale locale loads after a rapid switch and keeps edited text', async () => {
    setLocale('zh-CN')
    let resolveInitial: (value: unknown) => void = () => undefined
    const initialLoad = new Promise<unknown>((resolve) => {
      resolveInitial = resolve
    })
    vi.mocked(loadMonaco).mockImplementationOnce(
      () => initialLoad as ReturnType<typeof loadMonaco>,
    )

    const rendered = render(<MonacoEditor value="initial" onChange={() => undefined} />)
    setLocale('en-US')
    await waitFor(() => expect(monaco.create).toHaveBeenCalled())
    monaco.editorInstance.getValue.mockReturnValue('edited before locale settled')
    monaco.contentListener()
    setLocale('zh-CN')
    await waitFor(() => expect(monaco.create.mock.calls.at(-1)?.[1]).toMatchObject({
      value: 'edited before locale settled',
    }))

    const callsBeforeStaleLoad = monaco.create.mock.calls.length
    resolveInitial(monaco.api)
    await new Promise((resolve) => setTimeout(resolve, 0))
    expect(monaco.create).toHaveBeenCalledTimes(callsBeforeStaleLoad)
    rendered.unmount()
  })

  it('passes refined options, updates read-only line highlight, and shows a skeleton while loading MonacoEditor', async () => {
    let resolveLoad: (value: unknown) => void = () => undefined
    const pendingLoad = new Promise<unknown>((resolve) => {
      resolveLoad = resolve
    })
    vi.mocked(loadMonaco).mockImplementationOnce(
      () => pendingLoad as ReturnType<typeof loadMonaco>,
    )

    const { container, rerender, unmount } = render(<MonacoEditor value="{}" disabled={false} />)
    const shell = container.querySelector('.monaco-editor-shell')
    expect(shell).toHaveAttribute('aria-busy', 'true')
    expect(container.querySelector('.monaco-editor-skeleton')).toBeInTheDocument()
    expect(container.querySelector('.monaco-editor-container')).toBeInTheDocument()

    resolveLoad(monaco.api)
    await waitFor(() => expect(shell).toHaveAttribute('aria-busy', 'false'))
    expect(container.querySelector('.monaco-editor-skeleton')).not.toBeInTheDocument()
    expect(monaco.create.mock.calls.at(-1)?.[1]).toMatchObject({
      scrollBeyondLastLine: false,
      padding: { top: 12, bottom: 12 },
      fontSize: 13,
      lineHeight: 20,
      readOnly: false,
      renderLineHighlight: 'line',
    })

    rerender(<MonacoEditor value="{}" disabled />)
    expect(monaco.editorInstance.updateOptions).toHaveBeenCalledWith({
      readOnly: true,
      renderLineHighlight: 'none',
    })

    rerender(<MonacoEditor value="{}" disabled={false} />)
    expect(monaco.editorInstance.updateOptions).toHaveBeenCalledWith({
      readOnly: false,
      renderLineHighlight: 'line',
    })
    unmount()
  })

  it('renders DiffEditor with optional titles, bordered frame, refined options, and loading skeleton', async () => {
    let resolveLoad: (value: unknown) => void = () => undefined
    const pendingLoad = new Promise<unknown>((resolve) => {
      resolveLoad = resolve
    })
    vi.mocked(loadMonaco).mockImplementationOnce(
      () => pendingLoad as ReturnType<typeof loadMonaco>,
    )

    const { container, rerender, unmount } = render(
      <DiffEditor
        leftTitle="Current config"
        rightTitle="Pending snapshot"
        leftValue={{ a: 1 }}
        rightValue={{ a: 2 }}
      />,
    )
    const frame = container.querySelector('.diff-editor-frame')
    expect(frame).toHaveAttribute('aria-busy', 'true')
    expect(container.querySelector('.diff-editor-header')).toBeInTheDocument()
    expect(screen.getByText('Current config')).toBeInTheDocument()
    expect(screen.getByText('Pending snapshot')).toBeInTheDocument()
    expect(container.querySelector('.diff-editor-skeleton')).toBeInTheDocument()

    resolveLoad(monaco.api)
    await waitFor(() => expect(frame).toHaveAttribute('aria-busy', 'false'))
    expect(container.querySelector('.diff-editor-skeleton')).not.toBeInTheDocument()
    expect(monaco.createDiffEditor.mock.calls.at(-1)?.[1]).toMatchObject({
      scrollBeyondLastLine: false,
      padding: { top: 12, bottom: 12 },
      fontSize: 13,
      lineHeight: 20,
      renderLineHighlight: 'none',
    })

    rerender(<DiffEditor leftValue={{ a: 1 }} rightValue={{ a: 2 }} />)
    expect(container.querySelector('.diff-editor-header')).not.toBeInTheDocument()
    unmount()
  })

  it('surfaces loadMonaco failures with a retry button for MonacoEditor and DiffEditor', async () => {
    const user = userEvent.setup()
    vi.mocked(loadMonaco).mockRejectedValueOnce(new Error('monaco load failed'))

    const editorView = render(<MonacoEditor value="initial" />)
    const editorAlert = await screen.findByRole('alert')
    expect(editorAlert).toHaveTextContent('编辑器加载失败')
    expect(editorAlert).toHaveTextContent('monaco load failed')

    const callsBeforeEditorRetry = monaco.create.mock.calls.length
    await user.click(screen.getByRole('button', { name: /重\s*试/ }))
    await waitFor(() => expect(monaco.create).toHaveBeenCalledTimes(callsBeforeEditorRetry + 1))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    editorView.unmount()

    vi.mocked(loadMonaco).mockRejectedValueOnce(new Error('diff load failed'))
    const diffView = render(<DiffEditor leftValue={{ a: 1 }} rightValue={{ a: 2 }} />)
    const diffAlert = await screen.findByRole('alert')
    expect(diffAlert).toHaveTextContent('编辑器加载失败')
    expect(diffAlert).toHaveTextContent('diff load failed')

    const callsBeforeDiffRetry = monaco.createDiffEditor.mock.calls.length
    await user.click(screen.getByRole('button', { name: /重\s*试/ }))
    await waitFor(() => expect(monaco.createDiffEditor).toHaveBeenCalledTimes(callsBeforeDiffRetry + 1))
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
    diffView.unmount()
  })
})

describe('shared selectors and tags', () => {
  it('groups base, enum, and model types', () => {
    const groups = buildDataTypeGroups({
      models: [{ key: 'Server', name: '服务器' }],
      enums: [{ key: 'State', name: '状态' }],
      limitedModels: [],
      limit: false,
    })
    expect(groups.map((group) => group.label)).toEqual(['基本类型', '枚举', '模型'])
    expect(groups[1]?.options).toEqual([
      { label: '状态', value: '{"enumKey":"State"}' },
    ])
  })

  it('renders a selector and stable environment label', () => {
    render(
      <>
        <DataTypeSelector optionGroups={[{ label: '模型', options: [{ label: '服务器', value: 'server' }] }]} />
        <EnvironmentTag
          environment={{ id: 1, key: 'east', name: '华东环境', enabled: true, version: 1 }}
        />
      </>,
    )
    expect(screen.getByText('华东环境')).toBeInTheDocument()
    expect(environmentTagStyle({ id: 1, key: 'east', name: '华东环境', enabled: true, version: 1 })).not.toEqual(
      environmentTagStyle({ id: 2, key: 'west', name: '西部环境', enabled: true, version: 1 }),
    )
  })

  it('maps semantic environment roles to restrained low-saturation colors and marks disabled tags', () => {
    const prod = environmentTagStyle({ id: 1, key: 'prod', name: 'Production', enabled: true, version: 1 })
    const staging = environmentTagStyle({ id: 2, key: 'staging', name: 'Staging', enabled: true, version: 1 })
    const dev = environmentTagStyle({ id: 3, key: 'dev', name: 'Development', enabled: true, version: 1 })
    expect(prod).not.toEqual(staging)
    expect(staging).not.toEqual(dev)
    expect(prod).not.toEqual(dev)

    const { container } = render(
      <EnvironmentTag
        environment={{ id: 4, key: 'dev', name: 'Dev', enabled: false, version: 1 }}
      />,
    )
    expect(container.querySelector('.environment-tag')).toHaveClass('is-disabled')
  })

  it('formats date-time values consistently and handles missing or invalid inputs', () => {
    expect(formatDateTime(null)).toBe('-')
    expect(formatDateTime('')).toBe('-')
    expect(formatDateTime('not-a-date')).toBe('not-a-date')
    const formatted = formatDateTime('2026-03-04T05:06:07.000Z', 'zh-CN')
    expect(formatted).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
  })

  it('renders PageHeader breadcrumbs, title metadata, actions, and active sub-nav tabs', () => {
    render(
      <MemoryRouter initialEntries={['/projects/1/configs']}>
        <PageHeader
          breadcrumbs={[
            { title: '项目', to: '/projects' },
            { title: 'Demo Project' },
          ]}
          backTo="/projects"
          backLabel="返回项目"
          title="Demo Project"
          titleId="demo-title"
          titleExtra={<span>tag-extra</span>}
          subtitle="项目配置工作区"
          actions={<button type="button">创建配置</button>}
          tabs={[
            { key: 'configs', label: '配置', to: '/projects/1/configs' },
            { key: 'members', label: '项目成员', to: '/projects/1/members' },
            { key: 'settings', label: '项目设置', disabled: true },
          ]}
          activeTab="configs"
        />
      </MemoryRouter>,
    )

    expect(screen.getByRole('heading', { name: 'Demo Project' })).toHaveAttribute('id', 'demo-title')
    expect(screen.getByRole('button', { name: '返回项目' })).toBeInTheDocument()
    expect(screen.getByText('tag-extra')).toBeInTheDocument()
    expect(screen.getByText('项目配置工作区')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: '创建配置' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: '配置' })).toHaveAttribute('aria-current', 'page')
    expect(screen.getByText('项目设置')).toHaveAttribute('aria-disabled', 'true')
  })
})
