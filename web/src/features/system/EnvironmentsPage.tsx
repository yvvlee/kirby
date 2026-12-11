import { useMutation, useQuery } from '@tanstack/react-query'
import {
  Alert,
  App,
  Button,
  Form,
  Input,
  Modal,
  Switch,
  Table,
  Tag,
} from 'antd'
import { useEffect, useMemo, useState } from 'react'
import { useParams } from 'react-router-dom'
import { listProjectMembers } from '@/api/project-members'
import { createEnvironment, updateEnvironment } from '@/api/environments'
import type { Environment } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useAuth } from '@/auth/auth-state'
import { useEnvironment } from '@/auth/environment-state'
import ProjectWorkspaceHeader from '@/features/config-center/projects/ProjectWorkspaceHeader'
import { actionErrorMessage } from './errors'
import { useTranslation } from '@/i18n'
type EnvironmentForm = {
  projectID: number
  key: string
  name: string
  description: string
  enabled: boolean
}
export default function EnvironmentsPage() {
  const { t } = useTranslation()
  const { message } = App.useApp()
  const { user } = useAuth()
  const environmentState = useEnvironment()
  const { projectId: projectParam } = useParams()
  const projectId = Number(projectParam)
  if (!Number.isSafeInteger(projectId) || projectId <= 0)
    throw new Error(t('项目标识无效'))
  const members = useQuery({
    queryKey: queryKeys.projectMembers(projectId),
    queryFn: () => listProjectMembers(projectId),
  })
  const isOwner = members.data?.list.some(
    (member) =>
      String(member.user.id) === String(user?.id) && member.role === 'OWNER',
  )
  const [form] = Form.useForm<EnvironmentForm>()
  const [editing, setEditing] = useState<Environment | null>(null)
  const [open, setOpen] = useState(false)
  const [modalError, setModalError] = useState<unknown>(null)
  const save = useMutation({
    mutationFn: async (values: EnvironmentForm) =>
      editing
        ? updateEnvironment(editing.id, {
            ...values,
            projectID: Number(editing.projectID ?? projectId),
            version: editing.version,
          })
        : createEnvironment({
            ...values,
            projectID: projectId,
          }),
    onSuccess: () => environmentState.loadAvailable(),
  })
  const formInitialValues = useMemo<EnvironmentForm>(
    () =>
      editing
        ? {
            projectID: Number(editing.projectID ?? projectId),
            key: editing.key,
            name: editing.name,
            description: editing.description ?? '',
            enabled: Boolean(editing.enabled),
          }
        : {
            projectID: projectId,
            key: '',
            name: '',
            description: '',
            enabled: true,
          },
    [editing, projectId],
  )
  useEffect(() => {
    if (open) {
      form.setFieldsValue(formInitialValues)
    }
  }, [form, formInitialValues, open])
  const close = () => {
    setModalError(null)
    setOpen(false)
    setEditing(null)
    form.resetFields()
  }
  const showCreate = () => {
    setModalError(null)
    setEditing(null)
    setOpen(true)
  }
  const showEdit = (item: Environment) => {
    setModalError(null)
    setEditing(item)
    setOpen(true)
  }
  const submit = async (values: EnvironmentForm) => {
    setModalError(null)
    try {
      await save.mutateAsync(values)
      close()
      void message.success(t('环境已保存'))
    } catch (error: unknown) {
      setModalError(error)
    }
  }
  const projectEnvironments = environmentState.available.filter(
    (item) => String(item.projectID) === String(projectId),
  )
  return (
    <section className="catalog-page">
      <ProjectWorkspaceHeader projectId={projectId} activeTab="environments" />
      {environmentState.error ? (
        <Alert
          type="error"
          showIcon
          message={actionErrorMessage(environmentState.error, t('读取环境'))}
        />
      ) : null}
      {!isOwner ? (
        <Alert type="warning" showIcon message={t('只有项目 Owner 可以修改环境')} />
      ) : (
        <>
          <div className="resource-toolbar">
            <Button type="primary" onClick={showCreate}>
              {t('新建环境')}
            </Button>
          </div>
          <div className="table-container">
            <Table<Environment>
              rowKey="id"
              loading={!environmentState.initialized || environmentState.switching}
              dataSource={projectEnvironments}
              locale={{ emptyText: t('暂无环境') }}
              pagination={false}
              scroll={{ x: 760 }}
              columns={[
                {
                  title: t('名称'),
                  dataIndex: 'name',
                  width: 180,
                },
                {
                  title: t('标识'),
                  dataIndex: 'key',
                  width: 160,
                  render: (value: string) => <code className="tabular-nums">{value}</code>,
                },
                {
                  title: t('说明'),
                  dataIndex: 'description',
                },
                {
                  title: t('状态'),
                  width: 100,
                  render: (_, item) => (
                    <Tag color={item.enabled ? 'green' : 'default'}>
                      {t(item.enabled ? '启用' : '停用')}
                    </Tag>
                  ),
                },
                {
                  title: t('操作'),
                  width: 90,
                  fixed: 'right',
                  render: (_, item) => (
                    <Button type="link" onClick={() => showEdit(item)}>
                      {t('编辑')}
                    </Button>
                  ),
                },
              ]}
            />
          </div>
        </>
      )}
      <Modal
        title={editing ? t('编辑环境') : t('新建环境')}
        open={open}
        width={520}
        confirmLoading={save.isPending}
        okText={t('保存')}
        onCancel={close}
        onOk={() => form.submit()}
        afterClose={() => form.resetFields()}
        destroyOnHidden
      >
        {modalError ? (
          <Alert
            className="management-alert"
            type="error"
            showIcon
            message={actionErrorMessage(modalError, t('保存'))}
          />
        ) : null}
        <Form form={form} initialValues={formInitialValues} layout="vertical" onFinish={submit} preserve={false} autoComplete="off">
          <Form.Item
            label={t('环境标识')}
            name="key"
            rules={[
              {
                required: true,
                message: t('请输入环境标识'),
              },
              {
                max: 64,
                message: t('标识最多 64 个字符'),
              },
              {
                pattern: /^[a-z][a-z0-9-]*$/,
                message: t('只能使用小写字母、数字和连字符，且必须以字母开头'),
              },
            ]}
          >
            <Input disabled={Boolean(editing)} maxLength={64} placeholder={t('例如 production')} autoComplete="off" />
          </Form.Item>
          <Form.Item
            label={t('名称')}
            name="name"
            rules={[
              {
                required: true,
                message: t('请输入环境名称'),
              },
              {
                max: 64,
                message: t('名称最多 64 个字符'),
              },
            ]}
          >
            <Input maxLength={64} autoComplete="off" />
          </Form.Item>
          <Form.Item
            label={t('说明')}
            name="description"
            rules={[
              {
                max: 255,
                message: t('说明不能超过 255 个字符'),
              },
            ]}
          >
            <Input.TextArea rows={3} autoComplete="off" />
          </Form.Item>
          {editing ? (
            <Form.Item label={t('状态')} name="enabled" valuePropName="checked">
              <Switch checkedChildren={t('启用')} unCheckedChildren={t('停用')} />
            </Form.Item>
          ) : null}
        </Form>
      </Modal>
    </section>
  )
}
