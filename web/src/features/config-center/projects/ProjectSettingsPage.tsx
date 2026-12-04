import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Form, Input, Skeleton } from 'antd'
import { useEffect, useState } from 'react'
import { useParams } from 'react-router-dom'

import { getApiErrorMessage } from '@/api/errors'
import { listProjectMembers } from '@/api/project-members'
import { getProject, updateProject } from '@/api/projects'
import type { Identifier } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useAuth } from '@/auth/auth-state'
import { useEnvironment } from '@/auth/environment-state'
import { normalizeProjectDetail, type Project } from '@/features/config-center/queries'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'
import ProjectDangerZone from './ProjectDangerZone'
import ProjectWorkspaceHeader from './ProjectWorkspaceHeader'

type ProjectForm = { name: string; description: string }

function routeId(value: string | undefined, name: string): number {
  if (!value || !/^[1-9]\d*$/.test(value)) {
    throw localizedError('{{name}} 必须是正整数', { name }, TypeError)
  }
  return Number(value)
}

function ProjectSettingsForm({
  projectId,
  project,
  saveError,
  onSaveErrorChange,
}: {
  projectId: Identifier
  project: Project
  saveError: unknown
  onSaveErrorChange: (error: unknown) => void
}) {
  const { t } = useTranslation()
  const { message } = App.useApp()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const [form] = Form.useForm<ProjectForm>()

  const updateProjectMutation = useMutation({
    mutationFn: (values: ProjectForm) => updateProject(null, {
      ...values,
      id: project.id,
      version: project.version,
    }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['project-detail', String(projectId)] })
      if (environment.currentId !== null) {
        await queryClient.invalidateQueries({ queryKey: queryKeys.project(environment.currentId, projectId) })
      }
    },
  })

  useEffect(() => {
    form.setFieldsValue({
      name: project.name,
      description: project.description ?? '',
    })
  }, [form, project.description, project.name])

  const submitProjectSettings = async (values: ProjectForm) => {
    onSaveErrorChange(null)
    try {
      await updateProjectMutation.mutateAsync(values)
      void message.success(t('项目已更新'))
    } catch (error: unknown) {
      onSaveErrorChange(error)
    }
  }

  return (
    <Form
      className="settings-form"
      form={form}
      layout="vertical"
      initialValues={{ name: project.name, description: project.description ?? '' }}
      onValuesChange={() => {
        if (saveError) onSaveErrorChange(null)
      }}
      onFinish={submitProjectSettings}
      autoComplete="off"
    >
      <Form.Item
        label={t('项目名称')}
        name="name"
        rules={[{ required: true, message: t('请输入项目名称') }]}
      >
        <Input autoComplete="off" />
      </Form.Item>
      <Form.Item label={t('项目描述')} name="description">
        <Input.TextArea rows={3} autoComplete="off" />
      </Form.Item>
      <Button
        type="primary"
        htmlType="submit"
        loading={updateProjectMutation.isPending}
      >
        {t('保存设置')}
      </Button>
    </Form>
  )
}

export default function ProjectSettingsPage() {
  const { t } = useTranslation()
  const { projectId: projectParam } = useParams()
  const projectId = routeId(projectParam, 'projectId')
  const auth = useAuth()
  const [saveError, setSaveError] = useState<unknown>(null)

  const project = useQuery({
    queryKey: ['project-detail', String(projectId)],
    queryFn: async () => normalizeProjectDetail(await getProject(null, projectId)),
  })
  const members = useQuery({
    queryKey: ['project-members', String(projectId)],
    queryFn: () => listProjectMembers(projectId),
  })

  const projectRole = members.data?.list.find(
    (member) => String(member.user.id) === String(auth.user?.id),
  )?.role
  const isOwner = projectRole === 'OWNER'
  const showNonOwnerWarning = !members.isLoading && !members.error && !isOwner
  const isLoading = members.isLoading || (isOwner && project.isLoading)

  return (
    <section className="catalog-page">
      <ProjectWorkspaceHeader projectId={projectId} activeTab="settings" />
      <section className="management-panel">
        <header className="management-header">
          <div><h2>{t('项目设置')}</h2></div>
        </header>
        {members.error ? (
          <Alert
            className="management-alert"
            type="error"
            showIcon
            message={getApiErrorMessage(members.error, t('成员操作失败'))}
          />
        ) : null}
        {saveError ? (
          <Alert
            className="management-alert"
            type="error"
            showIcon
            message={getApiErrorMessage(saveError, t('保存项目失败'))}
          />
        ) : null}
        {showNonOwnerWarning ? (
          <Alert
            className="management-alert"
            type="warning"
            showIcon
            message={t('只有项目 Owner 可以修改项目设置')}
          />
        ) : null}
        {isOwner && project.data ? (
          <>
            <ProjectSettingsForm
              projectId={projectId}
              project={project.data}
              saveError={saveError}
              onSaveErrorChange={setSaveError}
            />
            <ProjectDangerZone projectId={project.data.id} projectName={project.data.name} />
          </>
        ) : isLoading ? (
          <Skeleton active paragraph={{ rows: 4 }} />
        ) : null}
      </section>
    </section>
  )
}
