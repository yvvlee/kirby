import { useQuery } from '@tanstack/react-query'
import { Alert, Select } from 'antd'
import { useEffect, useMemo } from 'react'

import { getApiErrorMessage } from '@/api/errors'
import { listProjectMembers } from '@/api/project-members'
import { getProject } from '@/api/projects'
import type { Identifier } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useAuth } from '@/auth/auth-state'
import { useEnvironment } from '@/auth/environment-state'
import EnvironmentTag from '@/components/EnvironmentTag/EnvironmentTag'
import PageHeader, { type PageHeaderTab } from '@/components/PageHeader/PageHeader'
import { normalizeProjectDetail } from '@/features/config-center/queries'
import { useTranslation } from '@/i18n'

export type ProjectWorkspaceTabKey =
  | 'configs'
  | 'members'
  | 'permissions'
  | 'environments'
  | 'api-keys'
  | 'settings'

type ProjectWorkspaceHeaderProps = {
  projectId: Identifier
  activeTab: ProjectWorkspaceTabKey
  titleId?: string | undefined
  routeEnvironmentId?: Identifier | undefined
  onEnvironmentChange?: ((environmentId: Identifier) => void) | undefined
}

/**
 * Renders the unified workspace header, environment selector, and routed sub-navigation tabs
 * across all project sub-pages.
 */
export default function ProjectWorkspaceHeader({
  projectId,
  activeTab,
  titleId,
  routeEnvironmentId,
  onEnvironmentChange,
}: ProjectWorkspaceHeaderProps) {
  const { t } = useTranslation()
  const auth = useAuth()
  const environment = useEnvironment()
  const { currentId, select } = environment

  const project = useQuery({
    queryKey: queryKeys.projectDetail(projectId),
    queryFn: async () => normalizeProjectDetail(await getProject(null, projectId)),
  })
  const members = useQuery({
    queryKey: queryKeys.projectMembers(projectId),
    queryFn: () => listProjectMembers(projectId),
  })

  const projectEnvironments = useMemo(
    () => environment.available.filter((item) => String(item.projectID) === String(projectId)),
    [environment.available, projectId],
  )
  const hasEnabledEnvironment = projectEnvironments.some((item) => item.enabled)
  const currentBelongsToProject = projectEnvironments.some(
    (item) => String(item.id) === String(currentId),
  )
  const routeEnvironment = routeEnvironmentId !== undefined
    ? projectEnvironments.find((item) => String(item.id) === String(routeEnvironmentId)) ?? null
    : null
  const activeEnvironment = routeEnvironment
    ?? (currentBelongsToProject ? environment.current : null)
    ?? projectEnvironments.find((item) => item.enabled)
    ?? projectEnvironments[0]
    ?? null

  useEffect(() => {
    if (routeEnvironment) {
      if (routeEnvironment.enabled && String(currentId) !== String(routeEnvironment.id)) {
        void select(routeEnvironment.id).catch(() => undefined)
      }
      return
    }
    if (!currentBelongsToProject) {
      const next = projectEnvironments.find((item) => item.enabled)
      if (next) void select(next.id).catch(() => undefined)
    }
  }, [currentBelongsToProject, currentId, projectEnvironments, routeEnvironment, select])

  const projectRole = members.data?.list.find(
    (member) => String(member.user.id) === String(auth.user?.id),
  )?.role
  const isOwner = projectRole === 'OWNER'
  const canManage = isOwner || projectRole === 'MAINTAINER'
  const canReadApiKeys =
    currentBelongsToProject &&
    (environment.hasPermission('project:api_key:read') ||
      environment.hasPermission('project:api_key:manage'))

  const targetEnvId = activeEnvironment?.id ?? null
  const projectTitle = project.data?.name ?? t('项目配置')

  const projectTabs: PageHeaderTab[] = [
    {
      key: 'configs',
      label: t('配置'),
      to: `/projects/${projectId}/configs`,
      disabled: !hasEnabledEnvironment,
    },
    ...(canManage
      ? [
          {
            key: 'members',
            label: t('项目成员'),
            to: `/projects/${projectId}/members`,
          },
          {
            key: 'permissions',
            label: t('环境权限'),
            disabled: !targetEnvId,
            to: targetEnvId
              ? `/projects/${projectId}/environments/${targetEnvId}/permissions`
              : undefined,
          },
        ]
      : []),
    ...(isOwner
      ? [
          {
            key: 'environments',
            label: t('环境管理'),
            to: `/projects/${projectId}/environments`,
          },
        ]
      : []),
    ...(canReadApiKeys
      ? [
          {
            key: 'api-keys',
            label: 'API Key',
            to: `/projects/${projectId}/api-keys`,
          },
        ]
      : []),
    ...(isOwner
      ? [
          {
            key: 'settings',
            label: t('项目设置'),
            to: `/projects/${projectId}/settings`,
          },
        ]
      : []),
  ]

  return (
    <>
      <PageHeader
        breadcrumbs={[
          { title: t('项目'), to: '/projects' },
          { title: projectTitle },
        ]}
        backTo="/projects"
        backLabel={t('返回项目')}
        title={projectTitle}
        titleId={titleId}
        titleExtra={<EnvironmentTag environment={activeEnvironment} />}
        subtitle={project.data?.description || undefined}
        actions={
          projectEnvironments.length ? (
            <div className="project-environment-selector">
              <label htmlFor="project-environment">{t('当前环境：')}</label>
              <Select<Identifier>
                id="project-environment"
                aria-label={t('项目环境')}
                value={activeEnvironment?.id ?? null}
                loading={environment.switching}
                options={projectEnvironments.map((item) => ({
                  label: item.name,
                  value: item.id,
                  disabled: activeTab === 'permissions' ? false : !item.enabled,
                }))}
                onChange={(value) => {
                  if (onEnvironmentChange) {
                    onEnvironmentChange(value)
                    return
                  }
                  void select(value).catch(() => undefined)
                }}
              />
            </div>
          ) : undefined
        }
        tabs={projectTabs}
        activeTab={activeTab}
      />
      {project.error ? (
        <Alert type="error" showIcon message={getApiErrorMessage(project.error, t('加载项目失败'))} />
      ) : null}
    </>
  )
}
