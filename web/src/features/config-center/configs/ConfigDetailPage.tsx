import { CheckOutlined, CopyOutlined, SaveOutlined } from '@ant-design/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Descriptions, Form, Input, Modal, Skeleton, Switch, Tabs, Tag, Tooltip } from 'antd'
import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'

import { updateConfig, updateConfigValue } from '@/api/configs'
import { getApiErrorMessage } from '@/api/errors'
import { queryKeys } from '@/app/query-keys'
import { positiveRouteId } from '@/app/routing'
import { useEnvironment } from '@/auth/environment-state'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'
import DataTypeSelector from '@/components/DataTypeSelector/DataTypeSelector'
import EnvironmentTag from '@/components/EnvironmentTag/EnvironmentTag'
import { createScopedFileUpload } from '@/components/FileUpload/scoped'
import MonacoEditor from '@/components/MonacoEditor/MonacoEditor'
import PageHeader from '@/components/PageHeader/PageHeader'
import SchemaForm, { type SchemaFormHandle } from '@/components/SchemaForm/SchemaForm'
import { parseEditorType, stringifyEditorType, toApiType, toEditorType } from '@/domain/type-codec'
import { getBaseTypeOptions } from '@/domain/schema'
import { formatDateTime } from '@/utils/format-time'
import {
  useConfigDetailQuery,
  useEnumsQuery,
  useModelsQuery,
  useProjectQuery,
  type ConfigEnum,
  type ConfigModel,
} from '../queries'
import { formatConfigJSON, getSaveShortcut } from './detail-model'

const EnumsPanel = lazy(() => import('@/features/config-center/enums/EnumsPanel'))
const ModelsPanel = lazy(() => import('@/features/config-center/models/ModelsPanel'))
const SnapshotsPanel = lazy(() => import('@/features/config-center/snapshots/SnapshotsPanel'))

const EMPTY_MODELS: ConfigModel[] = []
const EMPTY_ENUMS: ConfigEnum[] = []

type DefinitionForm = { description: string; type: string; isArray: boolean }

export default function ConfigDetailPage() {
  const { t, locale } = useTranslation()
  const params = useParams()
  const projectId = positiveRouteId('projectId', params.projectId)
  const configId = positiveRouteId('configId', params.configId)
  const navigate = useNavigate()
  const { message, modal } = App.useApp()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const projectEnvironments = useMemo(
    () => environment.available.filter((item) => String(item.projectID) === String(projectId)),
    [environment.available, projectId],
  )
  const { currentId, select } = environment
  useEffect(() => {
    const currentBelongsToProject = projectEnvironments.some((item) => String(item.id) === String(currentId))
    const next = currentBelongsToProject ? null : projectEnvironments.find((item) => item.enabled)
    if (next) {
      void select(next.id).catch(() => undefined)
    }
  }, [currentId, projectEnvironments, select])
  const project = useProjectQuery(environment.currentId, projectId)
  const detail = useConfigDetailQuery(environment.currentId, projectId, configId)
  const models = useModelsQuery(environment.currentId, projectId, configId)
  const enums = useEnumsQuery(environment.currentId, projectId, configId)
  const config = detail.data?.config
  const tree = detail.data?.tree
  const [activeTab, setActiveTab] = useState('content')
  const [previewValue, setPreviewValue] = useState('')
  const [isDirty, setIsDirty] = useState(false)
  const [copiedJson, setCopiedJson] = useState(false)
  const [definitionOpen, setDefinitionOpen] = useState(false)
  const [actionError, setActionError] = useState<unknown>(null)
  const [definitionError, setDefinitionError] = useState<unknown>(null)
  const [definitionForm] = Form.useForm<DefinitionForm>()
  const schemaForm = useRef<SchemaFormHandle>(null)
  const savedJsonRef = useRef('')
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const canWriteConfig = environment.hasPermission('config:write')
  const canReadSnapshots = environment.hasPermission('snapshot:read')
  const ScopedFileUpload = useMemo(() => environment.currentId === null ? undefined : createScopedFileUpload(environment.currentId, projectId), [environment.currentId, projectId])
  const refresh = () => environment.currentId === null ? Promise.resolve() : queryClient.invalidateQueries({ queryKey: queryKeys.config(environment.currentId, projectId, configId) })
  const saveValue = useMutation({
    mutationFn: (value: unknown) => {
      if (environment.currentId === null || !config) throw localizedError('配置尚未加载')
      return updateConfigValue(environment.currentId, { id: config.id, version: config.version, value: JSON.stringify(value) })
    },
    onSuccess: refresh,
  })
  const saveDefinition = useMutation({
    mutationFn: (values: DefinitionForm) => {
      if (environment.currentId === null || !config) throw localizedError('配置尚未加载')
      return updateConfig(environment.currentId, { id: config.id, description: values.description, type: toApiType(parseEditorType(values.type)), isArray: Boolean(values.isArray), version: config.version })
    },
    onSuccess: refresh,
  })

  useEffect(() => {
    if (!config) {
      savedJsonRef.current = ''
      setPreviewValue('')
      setIsDirty(false)
      return
    }
    try {
      const formatted = formatConfigJSON(config.value)
      savedJsonRef.current = formatted
      setPreviewValue(formatted)
      setIsDirty(false)
    } catch (error: unknown) {
      setActionError(error)
    }
  }, [config])

  useEffect(() => () => {
    if (copyTimerRef.current !== null) clearTimeout(copyTimerRef.current)
  }, [])

  useEffect(() => {
    if (!isDirty) return
    const handleBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault()
      event.returnValue = ''
    }
    window.addEventListener('beforeunload', handleBeforeUnload)
    return () => window.removeEventListener('beforeunload', handleBeforeUnload)
  }, [isDirty])

  const handleFormChange = useCallback((value: unknown) => {
    const nextJson = JSON.stringify(value, null, 2)
    setPreviewValue(nextJson)
    setIsDirty(nextJson !== savedJsonRef.current)
  }, [])

  const submitValue = useCallback(async () => {
    setActionError(null)
    try {
      if (!schemaForm.current) throw localizedError('配置表单尚未加载')
      const value = schemaForm.current.getValue()
      const formatted = JSON.stringify(value, null, 2)
      setPreviewValue(formatted)
      await saveValue.mutateAsync(value)
      savedJsonRef.current = formatted
      setIsDirty(false)
      void message.success(t('配置内容已保存'))
    } catch (error: unknown) { setActionError(error) }
  }, [message, saveValue, t])

  const submitValueRef = useRef(submitValue)
  submitValueRef.current = submitValue

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      const isSaveModifier = (event.metaKey && !event.ctrlKey) || (event.ctrlKey && !event.metaKey)
      if (!isSaveModifier || event.altKey || event.shiftKey || event.key.toLowerCase() !== 's') return
      if (activeTab !== 'content' || !canWriteConfig || !tree || definitionOpen) return
      event.preventDefault()
      if (!saveValue.isPending) {
        void submitValueRef.current()
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [activeTab, canWriteConfig, definitionOpen, saveValue.isPending, tree])

  const guardUnsaved = useCallback((action: () => void) => {
    if (!isDirty) {
      action()
      return
    }
    modal.confirm({
      title: t('放弃未保存更改'),
      content: t('当前配置有未保存的修改，切换或离开后修改将会丢失。'),
      okText: t('继续离开'),
      okButtonProps: { danger: true },
      cancelText: t('取消'),
      onOk: () => {
        if (config) {
          schemaForm.current?.setValue(config.value)
        }
        setPreviewValue(savedJsonRef.current)
        setIsDirty(false)
        action()
      },
    })
  }, [config, isDirty, modal, t])

  const copyJson = async () => {
    setActionError(null)
    try {
      if (typeof navigator.clipboard?.writeText !== 'function') throw localizedError('当前浏览器不支持安全剪贴板写入')
      await navigator.clipboard.writeText(previewValue)
      setCopiedJson(true)
      if (copyTimerRef.current !== null) clearTimeout(copyTimerRef.current)
      copyTimerRef.current = setTimeout(() => setCopiedJson(false), 2000)
      void message.success(t('已复制'))
    } catch (error: unknown) {
      setActionError(error)
    }
  }

  const definitionInitialValues = useMemo<DefinitionForm>(
    () => ({
      description: config?.description ?? '',
      type: config ? stringifyEditorType(config.type) : '',
      isArray: Boolean(config?.isArray),
    }),
    [config],
  )
  useEffect(() => {
    if (definitionOpen) {
      definitionForm.setFieldsValue(definitionInitialValues)
    }
  }, [definitionForm, definitionInitialValues, definitionOpen])

  const openDefinition = () => {
    if (!config) throw localizedError('配置尚未加载')
    setDefinitionError(null)
    setDefinitionOpen(true)
  }
  const submitDefinition = async (values: DefinitionForm) => {
    setDefinitionError(null)
    try { await saveDefinition.mutateAsync(values); setDefinitionOpen(false); definitionForm.resetFields(); void message.success(t('配置定义已更新')) } catch (error: unknown) { setDefinitionError(error) }
  }
  const baseTypeLabels = useMemo(() => {
    const labels = new Map<string, string>()
    for (const option of getBaseTypeOptions()) {
      const parsed = JSON.parse(option.value) as { baseType?: string }
      if (parsed.baseType) labels.set(parsed.baseType, option.label)
    }
    return labels
    // getBaseTypeOptions reads the active locale through the shared translator.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [locale])
  const editorType = config ? toEditorType(config.type) : null
  const typeLabel = editorType?.baseType
    ? baseTypeLabels.get(editorType.baseType) ?? editorType.baseType
    : editorType?.structureKey ?? editorType?.enumKey ?? t('未设置')
  const queryError = project.error ?? detail.error ?? models.error ?? enums.error
  const isLoadingDetail = detail.isLoading || models.isLoading || enums.isLoading || (!config && !queryError)
  const saveShortcut = getSaveShortcut()
  const saveButton = (
    <Button
      type="primary"
      icon={<SaveOutlined />}
      loading={saveValue.isPending}
      aria-keyshortcuts={saveShortcut?.ariaKeyShortcuts}
      onClick={() => void submitValue()}
    >
      {t('保存配置内容')}
    </Button>
  )

  return (
    <section className="config-detail" aria-labelledby="config-detail-title">
      <PageHeader
        breadcrumbs={[
          { title: t('项目'), to: '/projects', onClick: () => guardUnsaved(() => navigate('/projects')) },
          {
            title: project.data?.name ?? t('项目配置'),
            to: `/projects/${projectId}/configs`,
            onClick: () => guardUnsaved(() => navigate(`/projects/${projectId}/configs`)),
          },
          { title: config?.key ?? t('配置详情') },
        ]}
        backLabel={t('返回配置列表')}
        onBack={() => guardUnsaved(() => navigate(`/projects/${projectId}/configs`))}
        title={config?.key ?? t('配置详情')}
        titleId="config-detail-title"
        titleExtra={<EnvironmentTag environment={environment.current} />}
      />
      {actionError ?? queryError ? <Alert type="error" showIcon message={getApiErrorMessage(actionError ?? queryError, t(actionError ? '配置操作失败' : '加载配置详情失败'))} /> : null}
      {isLoadingDetail ? (
        <>
          <section className="config-summary" aria-busy="true">
            <Skeleton active paragraph={{ rows: 2 }} />
          </section>
          <section className="config-workspace" aria-busy="true">
            <Skeleton active paragraph={{ rows: 8 }} />
          </section>
        </>
      ) : null}
      {config ? (
        <section className="config-summary">
          <header className="catalog-header">
            <div className="config-summary-heading">
              <h2>{config.description || config.key}</h2>
              <p>
                {project.data?.name ? <>{project.data.name} · </> : null}
                <code className="tabular-nums">{config.key}</code>
              </p>
            </div>
            {canWriteConfig ? (
              <Button type="primary" onClick={openDefinition}>
                {t('修改配置定义')}
              </Button>
            ) : null}
          </header>
          <Descriptions
            className="config-summary-meta"
            bordered
            size="small"
            column={{ xs: 1, sm: 2, md: 4, lg: 4, xl: 4, xxl: 4 }}
            items={[
              { key: 'type', label: t('数据类型'), children: typeLabel },
              { key: 'array', label: t('数组'), children: config.isArray ? t('是') : t('否') },
              {
                key: 'updatedAt',
                label: t('更新时间'),
                children: <span className="tabular-nums">{formatDateTime(config.updatedAt, locale)}</span>,
              },
              { key: 'version', label: t('版本'), children: <span className="tabular-nums">{config.version}</span> },
            ]}
          />
        </section>
      ) : null}
      {config && !isLoadingDetail && !queryError ? <section className="config-workspace"><Tabs
        activeKey={activeTab}
        onChange={(nextTab) => {
          if (nextTab === activeTab) return
          if (activeTab === 'content' && isDirty) {
            guardUnsaved(() => setActiveTab(nextTab))
            return
          }
          setActiveTab(nextTab)
        }}
        items={[
          {
            key: 'content',
            label: t('配置内容'),
            children: (
              <>
                <div className="config-editor-grid">
                  <div className="form-pane">
                    {tree && ScopedFileUpload ? (
                      <SchemaForm
                        key={`${environment.currentId}:${projectId}:${configId}`}
                        ref={schemaForm}
                        config={tree}
                        value={config.value}
                        disabled={!canWriteConfig}
                        models={models.data ?? EMPTY_MODELS}
                        enums={enums.data ?? EMPTY_ENUMS}
                        fileUploadComponent={ScopedFileUpload}
                        onChange={handleFormChange}
                      />
                    ) : <Alert type="warning" message={t('配置结构不可用，请先修改配置定义。')} />}
                  </div>
                  <div className="json-pane">
                    <div className="json-pane-header">
                      <span>{t('JSON 预览')}</span>
                      <Button
                        size="small"
                        icon={copiedJson ? <CheckOutlined /> : <CopyOutlined />}
                        onClick={() => void copyJson()}
                      >
                        {copiedJson ? t('已复制') : t('复制')}
                      </Button>
                    </div>
                    <MonacoEditor value={previewValue} disabled />
                  </div>
                </div>
                {canWriteConfig && tree ? (
                  <div className="config-save-bar">
                    {isDirty ? <Tag color="warning">{t('有未保存更改')}</Tag> : null}
                    {saveShortcut ? <Tooltip title={saveShortcut.label}>{saveButton}</Tooltip> : saveButton}
                  </div>
                ) : null}
              </>
            ),
          },
          {
            key: 'models',
            label: t('模型定义'),
            children: activeTab === 'models' ? (
              <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
                <ModelsPanel projectId={projectId} configId={configId} enums={enums.data ?? EMPTY_ENUMS} onChanged={() => void refresh()} />
              </Suspense>
            ) : null,
          },
          {
            key: 'enums',
            label: t('枚举定义'),
            children: activeTab === 'enums' ? (
              <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
                <EnumsPanel projectId={projectId} configId={configId} onChanged={() => void refresh()} />
              </Suspense>
            ) : null,
          },
          ...(canReadSnapshots ? [{
            key: 'snapshots',
            label: t('快照'),
            children: activeTab === 'snapshots' ? (
              <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
                <SnapshotsPanel projectId={projectId} configId={configId} onChanged={() => void refresh()} />
              </Suspense>
            ) : null,
          }] : []),
        ]}
      /></section> : null}
      <Modal title={t('修改配置定义')} open={definitionOpen} width={560} confirmLoading={saveDefinition.isPending} onCancel={() => { setDefinitionOpen(false); setDefinitionError(null); definitionForm.resetFields() }} onOk={() => definitionForm.submit()} afterClose={() => definitionForm.resetFields()} destroyOnHidden>
        {definitionError ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(definitionError, t('配置操作失败'))} /> : null}
        <Form form={definitionForm} initialValues={definitionInitialValues} layout="vertical" onFinish={submitDefinition} preserve={false} autoComplete="off">
          <Form.Item label={t('配置标识')}><Input value={config?.key} disabled autoComplete="off" /></Form.Item><Form.Item label={t('配置描述')} name="description"><Input maxLength={255} showCount autoComplete="off" /></Form.Item><Form.Item label={t('数据类型')} name="type" rules={[{ required: true, message: t('请选择数据类型') }]}><DataTypeSelector models={models.data ?? EMPTY_MODELS} enums={enums.data ?? EMPTY_ENUMS} /></Form.Item><Form.Item label={t('数组')} name="isArray" valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
    </section>
  )
}
