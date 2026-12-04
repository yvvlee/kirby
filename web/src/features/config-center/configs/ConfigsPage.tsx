import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Modal, Space, Table, Tag } from 'antd'
import { useMemo, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'

import { createConfig, deleteConfig } from '@/api/configs'
import { getApiErrorMessage } from '@/api/errors'
import type { Identifier } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useEnvironment } from '@/auth/environment-state'
import ProjectWorkspaceHeader from '@/features/config-center/projects/ProjectWorkspaceHeader'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'
import { formatDateTime } from '@/utils/format-time'
import { type ConfigSummary, useConfigsQuery } from '../queries'

type ConfigForm = { key: string; description: string }

function routeId(value: string | undefined, name: string): number {
  if (!value || !/^[1-9]\d*$/.test(value)) throw localizedError('{{name}} 必须是正整数', { name }, TypeError)
  return Number(value)
}

export default function ConfigsPage() {
  const { t, locale } = useTranslation()
  const { projectId: projectParam } = useParams()
  const projectId = routeId(projectParam, 'projectId')
  const navigate = useNavigate()
  const { message, modal } = App.useApp()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const [keyInput, setKeyInput] = useState('')
  const [keyFilter, setKeyFilter] = useState('')
  const [form] = Form.useForm<ConfigForm>()
  const [open, setOpen] = useState(false)
  const [actionError, setActionError] = useState<unknown>(null)
  const [createError, setCreateError] = useState<unknown>(null)
  const projectEnvironments = useMemo(
    () => environment.available.filter((item) => String(item.project_id) === String(projectId)),
    [environment.available, projectId],
  )
  const currentBelongsToProject = projectEnvironments.some(
    (item) => String(item.id) === String(environment.currentId),
  )
  const canRead = currentBelongsToProject && environment.hasPermission('config:read')
  const configs = useConfigsQuery(canRead ? environment.currentId : null, projectId, keyFilter)
  const canWrite = currentBelongsToProject && environment.hasPermission('config:write')
  const save = useMutation({
    mutationFn: (values: ConfigForm) => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      return createConfig(environment.currentId, { ...values, project_id: projectId })
    },
    onSuccess: () => environment.currentId === null ? Promise.resolve() : queryClient.invalidateQueries({ queryKey: queryKeys.configs(environment.currentId, projectId) }),
  })
  const remove = useMutation({
    mutationFn: (configId: Identifier) => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      return deleteConfig(environment.currentId, configId)
    },
    onSuccess: () => environment.currentId === null ? Promise.resolve() : queryClient.invalidateQueries({ queryKey: queryKeys.configs(environment.currentId, projectId) }),
  })

  const submit = async (values: ConfigForm) => {
    setCreateError(null)
    try {
      await save.mutateAsync(values)
      setOpen(false)
      form.resetFields()
      void message.success(t('配置已创建'))
    } catch (error: unknown) { setCreateError(error) }
  }
  const confirmRemove = (config: ConfigSummary) => modal.confirm({
    title: t('删除配置'),
    content: t('确认删除配置“{{name}}”吗？', { name: config.description || config.key }),
    okText: t('删除'),
    okButtonProps: { danger: true },
    onOk: async () => {
      setActionError(null)
      try {
        await remove.mutateAsync(config.id)
        void message.success(t('配置已删除'))
      } catch (error: unknown) {
        setActionError(error)
        throw error
      }
    },
  })

  const error = actionError ?? configs.error
  return (
    <section className="catalog-page" aria-labelledby="configs-title">
      <ProjectWorkspaceHeader projectId={projectId} activeTab="configs" titleId="configs-title" />
      {error ? <Alert type="error" showIcon message={getApiErrorMessage(error, t('加载配置失败'))} /> : null}
      <div className="catalog-toolbar">
        <Form layout="inline" onFinish={() => setKeyFilter(keyInput.trim())} autoComplete="off">
          <Form.Item label={t('配置标识')}><Input allowClear value={keyInput} placeholder={t('输入完整配置标识')} onChange={(event) => setKeyInput(event.target.value)} onClear={() => setKeyFilter('')} autoComplete="off" /></Form.Item>
          <Button htmlType="submit" loading={configs.isFetching}>{t('搜索')}</Button>
        </Form>
        <Space>
          {canWrite ? <Button type="primary" onClick={() => { setCreateError(null); form.setFieldsValue({ key: '', description: '' }); setOpen(true) }}>{t('创建配置')}</Button> : null}
        </Space>
      </div>
      {canRead ? <Table<ConfigSummary>
        rowKey="id"
        loading={configs.isLoading}
        dataSource={configs.data ?? []}
        locale={{ emptyText: t('当前项目还没有配置') }}
        pagination={false}
        scroll={{ x: 820 }}
        columns={[
          { title: t('配置标识'), dataIndex: 'key', width: 190, render: (key: string) => <code className="tabular-nums">{key}</code> },
          { title: t('描述'), dataIndex: 'description' },
          { title: t('发布状态'), width: 120, align: 'center', render: (_, config) => <Tag color={config.isReleased ? 'green' : 'default'}>{config.isReleased ? t('已发布') : t('未发布')}</Tag> },
          { title: t('更新时间'), width: 190, render: (_, config) => <span className="tabular-nums">{formatDateTime(config.updatedAt, locale)}</span> },
          { title: t('操作'), width: 190, fixed: 'right', render: (_, config) => <div className="table-actions"><Button type="link" onClick={() => navigate(`/projects/${projectId}/configs/${config.id}`)}>{t('查看详情')}</Button>{canWrite ? <Button type="link" danger onClick={() => confirmRemove(config)}>{t('删除')}</Button> : null}</div> },
        ]}
      /> : <Alert type="info" message={t('当前环境未授予配置读取权限')} />}
      <Modal title={t('创建配置')} open={open} width={540} confirmLoading={save.isPending} onCancel={() => { setOpen(false); setCreateError(null); form.resetFields() }} onOk={() => form.submit()} afterClose={() => form.resetFields()} destroyOnHidden>
        {createError ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(createError, t('配置操作失败'))} /> : null}
        <Form form={form} layout="vertical" onFinish={submit} preserve={false} autoComplete="off">
          <Form.Item label={t('配置标识')} name="key" rules={[{ required: true, message: t('请输入配置标识') }, { pattern: /^[A-Za-z][A-Za-z0-9]*$/, message: t('配置标识只能包含字母和数字，且以字母开头') }]}><Input maxLength={64} placeholder={t('例如 FeatureFlags')} autoComplete="off" /></Form.Item>
          <Form.Item label={t('配置描述')} name="description"><Input.TextArea rows={3} maxLength={255} showCount autoComplete="off" /></Form.Item>
        </Form>
      </Modal>
    </section>
  )
}
