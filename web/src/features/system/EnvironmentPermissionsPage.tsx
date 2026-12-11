import { Alert, App, Button, Checkbox, Table } from 'antd'
import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate, useParams } from 'react-router-dom'
import { getApiErrorMessage } from '@/api/errors'
import { queryKeys } from '@/app/query-keys'
import { useEnvironment } from '@/auth/environment-state'
import ProjectWorkspaceHeader from '@/features/config-center/projects/ProjectWorkspaceHeader'
import { useTranslation } from '@/i18n'
import { projectRoleLabel } from '@/i18n/project-roles'
import {
  getEnvironmentPermissionMatrix,
  updateEnvironmentPermissionMatrix,
  type PermissionRole,
} from '@/api/environment-permissions'
export default function EnvironmentPermissionsPage() {
  const { t } = useTranslation()
  const { message } = App.useApp()
  const navigate = useNavigate()
  const environmentState = useEnvironment()
  const points = [
    {
      key: 'READ',
      name: t('读'),
    },
    {
      key: 'WRITE',
      name: t('写'),
    },
    {
      key: 'PUBLISH',
      name: t('发布/下线'),
    },
    {
      key: 'API_KEY_MANAGE',
      name: t('API Key 管理'),
    },
  ]
  const { projectId = '', environmentId = '' } = useParams()
  const cache = useQueryClient()
  const [roles, setRoles] = useState<PermissionRole[]>([])
  const matrix = useQuery({
    queryKey: queryKeys.environmentMatrix(environmentId),
    queryFn: () => getEnvironmentPermissionMatrix(environmentId),
  })
  useEffect(() => {
    if (matrix.data)
      setRoles(
        ['OWNER', 'MAINTAINER', 'MEMBER', 'GUEST'].map((role) => ({
          role,
          permissions:
            matrix.data.roles.find((item) => item.role === role)?.permissions ??
            [],
        })),
      )
  }, [matrix.data])
  const save = useMutation({
    mutationFn: () => updateEnvironmentPermissionMatrix(environmentId, roles),
    onSuccess: async () => {
      await cache.invalidateQueries()
      void message.success(t('权限已保存'))
    },
  })
  const toggle = (role: string, point: string, enabled: boolean) => {
    if (save.error || save.isSuccess) save.reset()
    setRoles((current) =>
      current.map((item) =>
        item.role === role
          ? {
              ...item,
              permissions: enabled
                ? [...item.permissions, point]
                : item.permissions.filter((value) => value !== point),
            }
          : item,
      ),
    )
  }
  const error = matrix.error ?? save.error
  return (
    <section className="catalog-page">
      <ProjectWorkspaceHeader
        projectId={projectId}
        activeTab="permissions"
        routeEnvironmentId={environmentId}
        onEnvironmentChange={(nextEnvironmentId) => {
          const target = environmentState.available.find(
            (item) => String(item.id) === String(nextEnvironmentId),
          )
          if (target?.enabled) void environmentState.select(nextEnvironmentId)
          navigate(`/projects/${projectId}/environments/${nextEnvironmentId}/permissions`)
        }}
      />
      {error ? (
        <Alert
          type="error"
          showIcon
          message={getApiErrorMessage(error, t('权限操作失败'))}
        />
      ) : null}
      <p className="secondary-text" style={{ margin: 0 }}>
        {t('Owner 始终拥有所有权限。更改仅影响当前环境。')}
      </p>
      <div className="table-container">
        <Table<PermissionRole>
          rowKey="role"
          loading={matrix.isLoading}
          dataSource={roles}
          pagination={false}
          scroll={{ x: 'max-content' }}
          columns={[
            {
              title: t('角色'),
              dataIndex: 'role',
              render: (role: string) => projectRoleLabel(role),
            },
            ...points.map((point) => ({
              title: point.name,
              render: (_: unknown, item: PermissionRole) => (
                <Checkbox
                  aria-label={`${projectRoleLabel(item.role)} ${point.name}`}
                  checked={
                    item.role === 'OWNER' || item.permissions.includes(point.key)
                  }
                  disabled={item.role === 'OWNER' || save.isPending}
                  onChange={(event) =>
                    toggle(item.role, point.key, event.target.checked)
                  }
                />
              ),
            })),
          ]}
        />
      </div>
      <div>
        <Button
          type="primary"
          loading={save.isPending}
          disabled={!matrix.data}
          onClick={() => save.mutate()}
        >
          {t('保存权限')}
        </Button>
      </div>
    </section>
  )
}
