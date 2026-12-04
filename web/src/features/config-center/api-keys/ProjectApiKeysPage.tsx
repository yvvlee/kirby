import { Alert } from 'antd'
import { useMemo } from 'react'
import { useParams } from 'react-router-dom'

import { useEnvironment } from '@/auth/environment-state'
import ApiKeysPanel from '@/features/config-center/api-keys/ApiKeysPanel'
import ProjectWorkspaceHeader from '@/features/config-center/projects/ProjectWorkspaceHeader'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'

function routeId(value: string | undefined, name: string): number {
  if (!value || !/^[1-9]\d*$/.test(value)) {
    throw localizedError('{{name}} 必须是正整数', { name }, TypeError)
  }
  return Number(value)
}

export default function ProjectApiKeysPage() {
  const { t } = useTranslation()
  const { projectId: projectParam } = useParams()
  const projectId = routeId(projectParam, 'projectId')
  const environment = useEnvironment()

  const projectEnvironments = useMemo(
    () => environment.available.filter((item) => String(item.project_id) === String(projectId)),
    [environment.available, projectId],
  )
  const currentBelongsToProject = projectEnvironments.some(
    (item) => String(item.id) === String(environment.currentId),
  )
  const canReadApiKeys =
    currentBelongsToProject &&
    (environment.hasPermission('project:api_key:read') ||
      environment.hasPermission('project:api_key:manage'))

  return (
    <section className="catalog-page">
      <ProjectWorkspaceHeader projectId={projectId} activeTab="api-keys" />
      {canReadApiKeys ? (
        <ApiKeysPanel projectId={projectId} />
      ) : (
        <Alert type="info" showIcon message={t('当前环境未授予 API Key 查看权限')} />
      )}
    </section>
  )
}
