import { DeleteOutlined, DownloadOutlined, ImportOutlined, MoreOutlined, PlusOutlined, ReloadOutlined, RollbackOutlined } from '@ant-design/icons'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Dropdown, Form, Input, Modal, Pagination, Select, Skeleton, Space, Table, Tag, type MenuProps } from 'antd'
import { useEffect, useMemo, useRef, useState } from 'react'

import { getMyPermissions } from '@/api/environments'
import { listConfigs } from '@/api/configs'
import { listProjects } from '@/api/projects'
import { createImportIdempotencyKey, exportSnapshot, importSnapshot, publishSnapshot, unpublishSnapshot, type ImportConflictStrategy } from '@/api/snapshot-imports'
import { createSnapshot, deleteSnapshot, getCurrentSnapshot, getSnapshot, listSnapshots, loadSnapshot, previewCreatingSnapshot } from '@/api/snapshots'
import type { Identifier } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useEnvironment } from '@/auth/environment-state'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'
import { isMissingSnapshotError, normalizeSnapshotList, parseSnapshotContent, SNAPSHOT_TAG_OPTIONS, snapshotActionError, snapshotStatusLabel, type SnapshotStatus } from '@/domain/snapshots'
import { formatDateTime } from '@/utils/format-time'
import { normalizeConfigList, type ConfigSummary, type Project } from '../queries'
import { nextImportRequestIdentity } from './import-request'
import SnapshotDiffView from './SnapshotDiffView'

type SnapshotRow = Record<string, unknown> & {
  id: Identifier
  description: string
  version: number
  createdBy?: string
  createdAt?: string
  tags: string[]
  status: SnapshotStatus
}
type CreateForm = { description: string; tags: string[] }
type ImportForm = {
  targetEnvironmentId: Identifier
  targetProjectId: Identifier
  targetConfigId?: Identifier
  conflictStrategy: ImportConflictStrategy
  description: string
  tags: string[]
}
const EMPTY_CREATE_FORM: CreateForm = { description: '', tags: [] }
const EMPTY_IMPORT_FORM: Partial<ImportForm> = { conflictStrategy: 'FAIL', description: '', tags: [] }

type ImportErrorState =
  | { key: string }
  | { error: unknown; action: string; suffix: string }
type Props = { projectId: Identifier; configId: Identifier; onChanged?: () => void }

function requireProjectList(reply: unknown): Project[] {
  if (typeof reply !== 'object' || reply === null || Array.isArray(reply)) {
    throw localizedError('项目列表响应缺少 list', {}, TypeError)
  }
  const source = reply as Record<string, unknown>
  if (!Array.isArray(source.list)) {
    throw localizedError('项目列表响应缺少 list', {}, TypeError)
  }
  return source.list as Project[]
}

function requireSnapshot(
  reply: unknown,
  action: 'current' | 'detail',
): Record<string, unknown> {
  if (typeof reply !== 'object' || reply === null || !('snapshot' in reply) || typeof reply.snapshot !== 'object' || reply.snapshot === null) {
    const message = action === 'current'
      ? '当前快照响应缺少 snapshot'
      : '快照详情响应缺少 snapshot'
    throw localizedError(message, {}, TypeError)
  }
  return reply.snapshot as Record<string, unknown>
}

function contentOf(snapshot: Record<string, unknown>): unknown {
  if (typeof snapshot.content !== 'string') throw localizedError('快照内容必须是非空 JSON 字符串', {}, TypeError)
  return parseSnapshotContent(snapshot.content)
}

async function readOptionalCurrentSnapshot(
  environmentId: Identifier,
  configId: Identifier,
): Promise<{ hasCurrent: boolean; content: unknown }> {
  try {
    const reply = await getCurrentSnapshot(environmentId, configId)
    return { hasCurrent: true, content: contentOf(requireSnapshot(reply, 'current')) }
  } catch (error: unknown) {
    if (isMissingSnapshotError(error)) {
      return { hasCurrent: false, content: {} }
    }
    throw error
  }
}

export default function SnapshotsPanel({ projectId, configId, onChanged }: Props) {
  const { t, locale } = useTranslation()
  const { message, modal } = App.useApp()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const [page, setPage] = useState({ page: 1, limit: 10 })
  const [createForm] = Form.useForm<CreateForm>()
  const [importForm] = Form.useForm<ImportForm>()
  const [createOpen, setCreateOpen] = useState(false)
  const [createDiff, setCreateDiff] = useState<{ current: unknown; preview: unknown; hasCurrent: boolean } | null>(null)
  const [compareOpen, setCompareOpen] = useState(false)
  const [compareTarget, setCompareTarget] = useState<SnapshotRow | null>(null)
  const [compareDiff, setCompareDiff] = useState<{ current: unknown; snapshot: unknown; hasCurrent: boolean } | null>(null)
  const [importOpen, setImportOpen] = useState(false)
  const [sourceSnapshot, setSourceSnapshot] = useState<SnapshotRow | null>(null)
  const [targetAllowed, setTargetAllowed] = useState(false)
  const [targetLoading, setTargetLoading] = useState(false)
  const [targetProjects, setTargetProjects] = useState<Project[]>([])
  const [targetConfigs, setTargetConfigs] = useState<ConfigSummary[]>([])
  const [actionError, setActionError] = useState<unknown>(null)
  const [createError, setCreateError] = useState<unknown>(null)
  const [compareError, setCompareError] = useState<unknown>(null)
  const [importError, setImportError] = useState<ImportErrorState | null>(null)
  const importRequest = useRef({ signature: '', key: '' })
  const createRequestSeq = useRef(0)
  const compareRequestSeq = useRef(0)
  const targetEnvRequestSeq = useRef(0)
  const targetConfigRequestSeq = useRef(0)
  const importInitialValues = useMemo<Partial<ImportForm> | null>(
    () =>
      sourceSnapshot
        ? {
            conflictStrategy: 'FAIL',
            description: sourceSnapshot.description,
            tags: [...sourceSnapshot.tags],
          }
        : null,
    [sourceSnapshot],
  )
  useEffect(() => {
    if (createOpen) {
      createForm.resetFields()
    }
  }, [createForm, createOpen])
  useEffect(() => {
    if (importOpen && importInitialValues) {
      importForm.setFieldsValue(importInitialValues)
    }
  }, [importForm, importInitialValues, importOpen])
  const canWrite = environment.hasPermission('snapshot:write')
  const canPublish = environment.hasPermission('snapshot:publish')
  const canExport = environment.hasPermission('snapshot:export')
  const snapshots = useQuery({
    queryKey: environment.currentId === null ? ['environment', 'none', 'snapshots'] : queryKeys.snapshots(environment.currentId, projectId, configId, { page }),
    queryFn: async () => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      const normalized = normalizeSnapshotList(await listSnapshots(environment.currentId, { projectID: projectId, configID: configId, page }))
      return { list: normalized.list as SnapshotRow[], page: { page: Number(normalized.page.page), limit: Number(normalized.page.limit), total: Number(normalized.page.total) } }
    },
    enabled: environment.currentId !== null,
  })
  const refresh = () => environment.currentId === null ? Promise.resolve() : queryClient.invalidateQueries({ queryKey: queryKeys.snapshots(environment.currentId, projectId, configId) })
  const create = useMutation({ mutationFn: (values: CreateForm) => { if (environment.currentId === null) throw localizedError('当前没有可用环境'); return createSnapshot(environment.currentId, { configID: configId, projectID: projectId, description: values.description, tags: values.tags }) }, onSuccess: refresh })
  const transfer = useMutation({
    mutationFn: async ({ operation, row }: { operation: 'restore' | 'publish' | 'unpublish' | 'delete'; row: SnapshotRow }) => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      if (operation === 'restore') return loadSnapshot(environment.currentId, row.id, configId)
      if (operation === 'publish') return publishSnapshot(environment.currentId, row.id, row.version)
      if (operation === 'unpublish') return unpublishSnapshot(environment.currentId, row.id, row.version)
      return deleteSnapshot(environment.currentId, row.id)
    },
    onSuccess: refresh,
  })
  const importing = useMutation({
    mutationFn: ({ targetEnvironmentId, request }: { targetEnvironmentId: Identifier; request: Parameters<typeof importSnapshot>[1] }) => importSnapshot(targetEnvironmentId, request),
  })

  const openCreate = async () => {
    if (!canWrite) throw localizedError('当前用户没有创建快照权限')
    if (environment.currentId === null) throw localizedError('当前没有可用环境')
    const requestId = ++createRequestSeq.current
    setCreateError(null); setCreateDiff(null); setCreateOpen(true)
    try {
      const [current, previewReply] = await Promise.all([
        readOptionalCurrentSnapshot(environment.currentId, configId),
        previewCreatingSnapshot(environment.currentId, configId),
      ])
      if (requestId !== createRequestSeq.current) return
      if (typeof previewReply.content !== 'string') throw localizedError('快照预览响应缺少 content', {}, TypeError)
      setCreateDiff({
        current: current.content,
        preview: parseSnapshotContent(previewReply.content),
        hasCurrent: current.hasCurrent,
      })
    } catch (error: unknown) {
      if (requestId !== createRequestSeq.current) return
      setCreateError(error)
    }
  }
  const submitCreate = async (values: CreateForm) => {
    setCreateError(null)
    try { await create.mutateAsync(values); ++createRequestSeq.current; setCreateOpen(false); setCreateDiff(null); createForm.resetFields(); void message.success(t('快照已创建')) } catch (error: unknown) { setCreateError(error) }
  }
  const openCompare = async (row: SnapshotRow) => {
    if (environment.currentId === null) throw localizedError('当前没有可用环境')
    const requestId = ++compareRequestSeq.current
    setCompareTarget(row); setCompareError(null); setCompareDiff(null); setCompareOpen(true)
    try {
      const [current, snapshotReply] = await Promise.all([
        readOptionalCurrentSnapshot(environment.currentId, configId),
        getSnapshot(environment.currentId, row.id),
      ])
      if (requestId !== compareRequestSeq.current) return
      setCompareDiff({
        current: current.content,
        snapshot: contentOf(requireSnapshot(snapshotReply, 'detail')),
        hasCurrent: current.hasCurrent,
      })
    } catch (error: unknown) {
      if (requestId !== compareRequestSeq.current) return
      setCompareError(error)
    }
  }
  const execute = async (operation: 'restore' | 'publish' | 'unpublish' | 'delete', row: SnapshotRow) => {
    setActionError(null)
    try { await transfer.mutateAsync({ operation, row }); if (operation === 'restore') onChanged?.(); void message.success(t(({ restore: '快照已还原', publish: '快照已发布', unpublish: '快照已下线', delete: '快照已删除' } as const)[operation])) } catch (error: unknown) { setActionError(error); throw error }
  }
  const confirmPublish = (row: SnapshotRow) => modal.confirm({
    title: t('发布快照'),
    content: t('确认在环境“{{environment}}”中发布快照“{{snapshot}}”吗？', {
      environment: environment.current?.name ?? '',
      snapshot: row.description || String(row.id),
    }),
    okText: t('发布'),
    onOk: () => execute('publish', row),
  })
  const confirmUnpublish = (row: SnapshotRow) => modal.confirm({
    title: t('下线快照'),
    content: t('确认在环境“{{environment}}”中下线快照“{{snapshot}}”吗？', {
      environment: environment.current?.name ?? '',
      snapshot: row.description || String(row.id),
    }),
    okText: t('下线'),
    okButtonProps: { danger: true },
    onOk: () => execute('unpublish', row),
  })
  const confirmRestore = (row: SnapshotRow) => modal.confirm({ title: t('还原快照'), content: t('还原会覆盖尚未保存为快照的配置，是否继续？'), okText: t('还原'), onOk: () => execute('restore', row) })
  const confirmDelete = (row: SnapshotRow) => modal.confirm({ title: t('删除快照'), content: t('确认删除快照“{{name}}”吗？', { name: row.description }), okText: t('删除'), okButtonProps: { danger: true }, onOk: () => execute('delete', row) })
  const download = async (row: SnapshotRow) => {
    if (!canExport) throw localizedError('当前用户没有导出快照权限')
    if (environment.currentId === null) throw localizedError('当前没有可用环境')
    setActionError(null)
    try {
      const reply = await exportSnapshot(environment.currentId, row.id)
      const url = URL.createObjectURL(new Blob([JSON.stringify(reply, null, 2)], { type: 'application/json' }))
      try { const link = document.createElement('a'); link.href = url; link.download = `kirby-snapshot-${row.id}.json`; link.click() } finally { URL.revokeObjectURL(url) }
    } catch (error: unknown) { setActionError(error) }
  }
  const openImport = (row: SnapshotRow) => {
    if (!canExport) throw localizedError('当前用户没有导出源快照权限')
    ++targetEnvRequestSeq.current
    ++targetConfigRequestSeq.current
    const key = createImportIdempotencyKey()
    importRequest.current = { signature: '', key }
    setSourceSnapshot(row); setTargetAllowed(false); setTargetLoading(false); setTargetProjects([]); setTargetConfigs([]); setImportError(null)
    setImportOpen(true)
  }
  const loadTargetEnvironment = async (targetEnvironmentId: Identifier) => {
    const requestId = ++targetEnvRequestSeq.current
    ++targetConfigRequestSeq.current
    setTargetLoading(true); setImportError(null); setTargetAllowed(false); setTargetProjects([]); setTargetConfigs([]); importForm.resetFields(['targetProjectId', 'targetConfigId'])
    try {
      const permissions = await getMyPermissions(targetEnvironmentId)
      if (requestId !== targetEnvRequestSeq.current) return
      if (!Array.isArray(permissions.permissions)) throw localizedError('目标环境权限响应缺少 permissions', {}, TypeError)
      const declared = new Set(permissions.permissions)
      if (!declared.has('snapshot:import') || !declared.has('config:write')) { setImportError({ key: '当前用户没有目标环境的快照导入或配置写入权限。' }); return }
      setTargetAllowed(true)
      const projectsReply = await listProjects(targetEnvironmentId, {})
      if (requestId !== targetEnvRequestSeq.current) return
      setTargetProjects(requireProjectList(projectsReply))
    } catch (error: unknown) {
      if (requestId !== targetEnvRequestSeq.current) return
      setImportError({ error, action: '读取目标环境权限和项目', suffix: '当前导入表单已保留。' })
    } finally {
      if (requestId === targetEnvRequestSeq.current) setTargetLoading(false)
    }
  }
  const loadTargetConfigs = async (targetProjectId: Identifier) => {
    const requestId = ++targetConfigRequestSeq.current
    setTargetConfigs([]); setImportError(null); importForm.setFieldValue('targetConfigId', undefined)
    const targetEnvironmentId = importForm.getFieldValue('targetEnvironmentId')
    try {
      const configsReply = await listConfigs(targetEnvironmentId, { projectID: targetProjectId })
      if (requestId !== targetConfigRequestSeq.current) return
      setTargetConfigs(normalizeConfigList(configsReply))
    } catch (error: unknown) {
      if (requestId !== targetConfigRequestSeq.current) return
      setImportError({ error, action: '读取目标配置', suffix: '当前导入表单已保留。' })
    }
  }
  const submitImport = async (values: ImportForm) => {
    if (!targetAllowed) throw localizedError('目标环境没有快照导入权限')
    if (!sourceSnapshot || environment.currentId === null) throw localizedError('源快照尚未选择')
    if (values.conflictStrategy === 'REPLACE' && !values.targetConfigId) { setImportError({ key: '替换策略必须选择目标配置。' }); return }
    const base = { sourceEnvironmentID: environment.currentId, sourceSnapshotID: sourceSnapshot.id, targetProjectID: values.targetProjectId, description: values.description, tags: values.tags, conflictStrategy: values.conflictStrategy, ...(values.conflictStrategy === 'REPLACE' ? { targetConfigID: values.targetConfigId } : {}) }
    const signature = JSON.stringify({ ...base, targetEnvironmentID: values.targetEnvironmentId })
    importRequest.current = nextImportRequestIdentity(importRequest.current, signature, createImportIdempotencyKey)
    setImportError(null)
    try {
      const reply = await importing.mutateAsync({ targetEnvironmentId: values.targetEnvironmentId, request: { ...base, idempotencyKey: importRequest.current.key } })
      if (!reply.snapshot) throw localizedError('快照导入响应缺少 snapshot', {}, TypeError)
      void message.success(t(reply.replayed ? '已返回上次导入结果' : '快照已导入'))
      setImportOpen(false); setSourceSnapshot(null); importForm.resetFields()
    } catch (error: unknown) { setImportError({ error, action: '从源环境导出或向目标环境导入', suffix: '当前导入表单已保留，可重试同一请求。' }) }
  }

  const leftDiffTitle = environment.current?.name
    ? t('当前配置（{{environment}}）', { environment: environment.current.name })
    : t('当前配置')
  const compareRightTitle = compareTarget ? (
    <>
      <code className="tabular-nums">{t('快照 #{{id}}', { id: String(compareTarget.id) })}</code>
      {compareTarget.description ? <span>{compareTarget.description}</span> : null}
      {compareTarget.createdAt ? (
        <span className="tabular-nums">{formatDateTime(compareTarget.createdAt, locale)}</span>
      ) : null}
    </>
  ) : (
    t('所选快照')
  )
  const error = actionError ?? snapshots.error
  const conflictStrategy = Form.useWatch('conflictStrategy', importForm)
  const importErrorMessage = importError === null
    ? ''
    : 'key' in importError
      ? t(importError.key)
      : snapshotActionError(importError.error, t(importError.action), t(importError.suffix))
  return (
    <section aria-label={t('快照管理')} className="resource-panel">
      {error ? <Alert className="management-alert" type="error" showIcon message={snapshotActionError(error, t(actionError ? '执行快照操作' : '读取快照'))} /> : null}
      <header className="resource-toolbar"><Space><Button size="small" icon={<ReloadOutlined />} loading={snapshots.isFetching} onClick={() => void snapshots.refetch()}>{t('刷新')}</Button>{canWrite ? <Button type="primary" size="small" icon={<PlusOutlined />} onClick={() => void openCreate()}>{t('创建快照')}</Button> : null}</Space></header>
      <Table<SnapshotRow> rowKey="id" loading={snapshots.isLoading} dataSource={snapshots.data?.list ?? []} locale={{ emptyText: t('当前配置还没有快照') }} pagination={false} scroll={{ x: 1000 }} columns={[
        { title: t('ID'), dataIndex: 'id', width: 80, render: (id: Identifier) => <code className="tabular-nums">{id}</code> },
        { title: t('描述'), dataIndex: 'description', width: 220 },
        { title: t('标签'), width: 180, render: (_, row) => row.tags.map((tag) => {
          const option = SNAPSHOT_TAG_OPTIONS.find((item) => item.value === tag)
          return <Tag key={tag}>{option ? t(option.label) : tag}</Tag>
        }) },
        { title: t('状态'), width: 110, render: (_, row) => <Tag color={row.status === 'RELEASED' ? 'green' : 'default'}>{t(snapshotStatusLabel(row.status))}</Tag> },
        { title: t('创建人'), dataIndex: 'createdBy', width: 130 },
        { title: t('创建时间'), width: 190, render: (_, row) => <span className="tabular-nums">{formatDateTime(row.createdAt, locale)}</span> },
        {
          title: t('操作'),
          width: 170,
          fixed: 'right',
          render: (_, row) => {
            const moreItems: MenuProps['items'] = [
              ...(canWrite ? [{ key: 'restore', icon: <RollbackOutlined />, label: t('还原'), onClick: () => confirmRestore(row) }] : []),
              ...(canExport ? [
                { key: 'export', icon: <DownloadOutlined />, label: t('导出'), onClick: () => void download(row) },
                { key: 'import', icon: <ImportOutlined />, label: t('导入到环境'), onClick: () => openImport(row) },
              ] : []),
              ...(canWrite && row.status === 'UNRELEASED' ? [{ key: 'delete', icon: <DeleteOutlined />, label: t('删除'), danger: true, onClick: () => confirmDelete(row) }] : []),
            ]
            return (
              <div className="table-actions">
                <Button type="link" onClick={() => void openCompare(row)}>{t('比较')}</Button>
                {canPublish && row.status === 'UNRELEASED' ? <Button type="link" onClick={() => confirmPublish(row)}>{t('发布')}</Button> : null}
                {canPublish && row.status === 'RELEASED' ? <Button type="link" onClick={() => confirmUnpublish(row)}>{t('下线')}</Button> : null}
                {moreItems.length > 0 ? (
                  <Dropdown menu={{ items: moreItems }} trigger={['click']} placement="bottomRight">
                    <Button type="text" size="small" icon={<MoreOutlined />} aria-label={t('更多')} />
                  </Dropdown>
                ) : null}
              </div>
            )
          },
        },
      ]} />
      <Pagination className="resource-pagination" current={snapshots.data?.page.page || page.page} pageSize={snapshots.data?.page.limit || page.limit} total={snapshots.data?.page.total || 0} showSizeChanger pageSizeOptions={[10, 20, 50, 100]} onChange={(nextPage, limit) => setPage({ page: limit === page.limit ? nextPage : 1, limit })} />
      <Modal title={t('创建快照')} open={createOpen} width="min(1100px, calc(100vw - 32px))" confirmLoading={create.isPending} okText={t('创建')} onCancel={() => { ++createRequestSeq.current; setCreateOpen(false); setCreateError(null); setCreateDiff(null); createForm.resetFields() }} onOk={() => createForm.submit()} destroyOnHidden>
        {createError ? <Alert className="management-alert" type="error" showIcon message={snapshotActionError(createError, t('执行快照操作'))} /> : null}
        <Form form={createForm} layout="vertical" initialValues={EMPTY_CREATE_FORM} onFinish={submitCreate} preserve={false} autoComplete="off"><Form.Item label={t('快照标签')} name="tags" rules={[{ required: true, type: 'array', min: 1, message: t('请选择快照标签') }]}><Select mode="multiple" options={SNAPSHOT_TAG_OPTIONS.map((option) => ({
          ...option,
          label: t(option.label),
        }))} /></Form.Item><Form.Item label={t('快照描述')} name="description" rules={[{ required: true, message: t('请输入快照描述') }, { min: 2, max: 255, message: t('快照描述长度为 2 到 255 个字符') }]}><Input.TextArea rows={3} maxLength={255} showCount autoComplete="off" /></Form.Item></Form>
        {createDiff ? (
          <SnapshotDiffView
            environmentId={environment.currentId}
            projectId={projectId}
            leftTitle={createDiff.hasCurrent ? leftDiffTitle : t('无当前快照')}
            rightTitle={t('待创建快照')}
            leftSnapshot={createDiff.current}
            rightSnapshot={createDiff.preview}
            hasLeftSnapshot={createDiff.hasCurrent}
          />
        ) : createError ? null : <Skeleton active paragraph={{ rows: 6 }} />}
      </Modal>
      <Modal title={t('比较快照')} open={compareOpen} width="min(1100px, calc(100vw - 32px))" footer={null} onCancel={() => { ++compareRequestSeq.current; setCompareOpen(false); setCompareTarget(null); setCompareError(null); setCompareDiff(null) }} destroyOnHidden>
        {compareError ? <Alert className="management-alert" type="error" showIcon message={snapshotActionError(compareError, t('读取快照'))} /> : null}
        {compareDiff ? (
          <SnapshotDiffView
            environmentId={environment.currentId}
            projectId={projectId}
            leftTitle={compareDiff.hasCurrent ? leftDiffTitle : t('无当前快照')}
            rightTitle={compareRightTitle}
            leftSnapshot={compareDiff.current}
            rightSnapshot={compareDiff.snapshot}
            hasLeftSnapshot={compareDiff.hasCurrent}
          />
        ) : compareError ? null : <Skeleton active paragraph={{ rows: 6 }} />}
      </Modal>
      <Modal title={t('导入快照到目标环境')} open={importOpen} width={680} confirmLoading={importing.isPending} okText={t('导入')} okButtonProps={{ disabled: !targetAllowed }} onCancel={() => { ++targetEnvRequestSeq.current; ++targetConfigRequestSeq.current; setTargetLoading(false); setImportOpen(false); setSourceSnapshot(null); setImportError(null); importForm.resetFields() }} onOk={() => importForm.submit()} destroyOnHidden>
        {importErrorMessage ? <Alert className="management-alert" type="error" showIcon message={importErrorMessage} /> : null}
        <Form form={importForm} layout="vertical" initialValues={importInitialValues ?? EMPTY_IMPORT_FORM} onFinish={submitImport} preserve={false} autoComplete="off"><Form.Item label={t('源快照')}><Input value={t('【{{environmentName}}】环境 / 【{{snapshotDescription}}(id: {{snapshotId}})】', { environmentName: environment.current?.name || String(environment.currentId ?? ''), snapshotDescription: sourceSnapshot?.description ?? '', snapshotId: sourceSnapshot?.id ?? '' })} disabled autoComplete="off" /></Form.Item><Form.Item label={t('目标环境')} name="targetEnvironmentId" rules={[{ required: true, message: t('请选择目标环境') }]}><Select loading={targetLoading} options={environment.available.map((item) => ({ label: item.name, value: item.id, disabled: !item.enabled }))} onChange={(value) => void loadTargetEnvironment(value)} /></Form.Item><Form.Item label={t('目标项目')} name="targetProjectId" rules={[{ required: true, message: t('请选择目标项目') }]}><Select disabled={!targetAllowed} options={targetProjects.map((item) => ({ label: item.name, value: item.id }))} onChange={(value) => void loadTargetConfigs(value)} /></Form.Item><Form.Item label={t('冲突策略')} name="conflictStrategy" rules={[{ required: true, message: t('请选择冲突策略') }]}><Select options={[{ label: t('冲突时报错并创建新配置'), value: 'FAIL' }, { label: t('替换指定配置'), value: 'REPLACE' }]} /></Form.Item>{conflictStrategy === 'REPLACE' ? <Form.Item label={t('目标配置')} name="targetConfigId" rules={[{ required: true, message: t('请选择目标配置') }]}><Select options={targetConfigs.map((item) => ({ label: item.description || item.key, value: item.id }))} /></Form.Item> : null}<Form.Item label={t('快照描述')} name="description" rules={[{ required: true, message: t('请输入快照描述') }, { min: 2, max: 255, message: t('快照描述长度为 2 到 255 个字符') }]}><Input maxLength={255} autoComplete="off" /></Form.Item><Form.Item label={t('快照标签')} name="tags"><Select mode="multiple" options={SNAPSHOT_TAG_OPTIONS.map((option) => ({
          ...option,
          label: t(option.label),
        }))} /></Form.Item></Form>
      </Modal>
    </section>
  )
}
