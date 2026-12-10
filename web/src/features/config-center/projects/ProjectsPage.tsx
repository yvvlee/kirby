import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Empty, Form, Input, Modal } from 'antd'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { createProject } from '@/api/projects'
import { getApiErrorMessage } from '@/api/errors'
import { queryKeys } from '@/app/query-keys'
import { useAuth } from '@/auth/auth-state'
import { useEnvironment } from '@/auth/environment-state'
import EnvironmentTag from '@/components/EnvironmentTag/EnvironmentTag'
import PageHeader from '@/components/PageHeader/PageHeader'
import { useTranslation } from '@/i18n'
import { useProjectsQuery } from '../queries'

type ProjectForm = { key: string; name: string; description: string }

export default function ProjectsPage() {
  const { t } = useTranslation()
  const { message } = App.useApp()
  const navigate = useNavigate()
  const { user: authUser } = useAuth()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const [keywordInput, setKeywordInput] = useState('')
  const [keyword, setKeyword] = useState('')
  const projects = useProjectsQuery(null, keyword)
  const canWrite = Boolean(authUser)
  const [form] = Form.useForm<ProjectForm>()
  const [open, setOpen] = useState(false)
  const [createError, setCreateError] = useState<unknown>(null)
  const save = useMutation({
    mutationFn: (values: ProjectForm) => createProject(null, values),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.globalProjects() }),
  })

  useEffect(() => {
    const trimmed = keywordInput.trim()
    if (trimmed === keyword) return
    const timer = window.setTimeout(() => setKeyword(trimmed), 250)
    return () => window.clearTimeout(timer)
  }, [keywordInput, keyword])

  const close = () => {
    setCreateError(null)
    setOpen(false)
    form.resetFields()
  }
  const showCreate = () => {
    setCreateError(null)
    form.setFieldsValue({ key: '', name: '', description: '' })
    setOpen(true)
  }
  const submit = async (values: ProjectForm) => {
    setCreateError(null)
    try {
      await save.mutateAsync(values)
      close()
      void message.success(t('项目已创建'))
    } catch (error: unknown) {
      setCreateError(error)
    }
  }

  return (
    <section className="catalog-page" aria-labelledby="projects-title">
      <PageHeader
        title={t('项目')}
        titleId="projects-title"
        actions={canWrite ? <Button type="primary" onClick={showCreate}>{t('创建项目')}</Button> : null}
      />
      {projects.error ? <Alert type="error" showIcon message={getApiErrorMessage(projects.error, t('加载项目失败'))} /> : null}
      <Form className="filter-bar" layout="inline" onFinish={() => setKeyword(keywordInput.trim())} autoComplete="off">
        <Form.Item label={t('项目名称')}>
          <Input
            allowClear
            aria-label={t('按名称或描述搜索')}
            value={keywordInput}
            placeholder={t('按名称或描述搜索')}
            onChange={(event) => setKeywordInput(event.target.value)}
            onClear={() => {
              setKeywordInput('')
              setKeyword('')
            }}
            autoComplete="off"
          />
        </Form.Item>
        <Button htmlType="submit" loading={projects.isFetching}>{t('搜索')}</Button>
      </Form>
      <div className="project-grid" aria-busy={projects.isFetching}>
        {(projects.data ?? []).map((project) => {
          const projectEnvironments = environment.available.filter((item) => String(item.projectID) === String(project.id))
          const openEnvironment = async (environmentId: number | string) => {
            try {
              await environment.select(environmentId)
              navigate(`/projects/${project.id}/configs`)
            } catch (error: unknown) {
              void message.error(getApiErrorMessage(error))
            }
          }
          const openProject = () => {
            const first = projectEnvironments.find((item) => item.enabled)
            if (first) void openEnvironment(first.id)
            else navigate(`/projects/${project.id}/environments`)
          }
          return (
            <article
              key={project.id}
              className="project-tile"
              tabIndex={0}
              role="link"
              onClick={openProject}
              onKeyDown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                  event.preventDefault()
                  openProject()
                }
              }}
            >
              <div className="project-heading"><div><h2>{project.name}</h2><code className="tabular-nums">{project.key}</code></div></div>
              <p>{project.description || t('暂无描述')}</p>
              <div className="project-environments" aria-label={t('{{name}} 的环境', { name: project.name })}>
                {projectEnvironments.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="project-env-trigger"
                    disabled={!item.enabled}
                    onClick={(event) => {
                      event.stopPropagation()
                      if (item.enabled) void openEnvironment(item.id)
                    }}
                  >
                    <EnvironmentTag environment={item} disabled={!item.enabled} />
                  </button>
                ))}
                {!projectEnvironments.length ? <span>{t('暂无可用环境')}</span> : null}
              </div>
            </article>
          )
        })}
      </div>
      {!projects.isLoading && !projects.data?.length ? <Empty description={t('暂无项目')} /> : null}
      <Modal title={t('创建项目')} open={open} width="min(520px, calc(100vw - 32px))" confirmLoading={save.isPending} okText={t('保存')} onCancel={close} onOk={() => form.submit()} afterClose={() => form.resetFields()} destroyOnHidden>
        {createError ? (
          <Alert
            className="management-alert"
            type="error"
            showIcon
            message={getApiErrorMessage(createError, t('{{action}}失败', { action: t('创建项目') }))}
          />
        ) : null}
        <Form form={form} layout="vertical" onFinish={submit} preserve={false} autoComplete="off">
          <Form.Item label={t('项目标识')} name="key" rules={[{ required: true, message: t('请输入项目标识') }, { pattern: /^[A-Za-z][A-Za-z0-9]*$/, message: t('项目标识只能包含字母和数字，且以字母开头') }]}><Input maxLength={64} placeholder={t('例如 DemoConfig')} autoComplete="off" /></Form.Item>
          <Form.Item label={t('项目名称')} name="name" rules={[{ required: true, message: t('请输入项目名称') }]}><Input maxLength={64} showCount autoComplete="off" /></Form.Item>
          <Form.Item label={t('项目描述')} name="description"><Input.TextArea rows={3} maxLength={255} showCount autoComplete="off" /></Form.Item>
        </Form>
      </Modal>
    </section>
  )
}
