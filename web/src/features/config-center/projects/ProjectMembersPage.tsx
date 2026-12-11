import {
  Alert,
  App,
  Button,
  Form,
  Popconfirm,
  Select,
  Space,
  Table,
  Tag,
  Typography,
} from 'antd'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'
import { useState } from 'react'
import { queryKeys } from '@/app/query-keys'
import { useAuth } from '@/auth/auth-state'
import { getApiErrorMessage } from '@/api/errors'
import {
  addProjectMember,
  listProjectMembers,
  removeProjectMember,
  searchProjectUsers,
  updateProjectMemberRole,
  type ProjectMember,
} from '@/api/project-members'
import ProjectWorkspaceHeader from './ProjectWorkspaceHeader'
import { formatDateTime } from '@/utils/format-time'
import { getRegistrationStatus } from '@/api/auth'
import {
  createProjectInvitation,
  revokeProjectInvitation,
} from '@/api/project-invitations'
import { useTranslation } from '@/i18n'
import { projectRoleLabel } from '@/i18n/project-roles'
const roles = ['OWNER', 'MAINTAINER', 'MEMBER', 'GUEST']
export default function ProjectMembersPage() {
  const { t, locale } = useTranslation()
  const { message } = App.useApp()
  const { projectId = '' } = useParams()
  const auth = useAuth()
  const cache = useQueryClient()
  const [keyword, setKeyword] = useState('')
  const [inviteRole, setInviteRole] = useState('GUEST')
  const [form] = Form.useForm()
  const queryKey = queryKeys.projectMembers(projectId)
  const members = useQuery({
    queryKey,
    queryFn: () => listProjectMembers(projectId),
  })
  const ownRole = members.data?.list.find(
    (member) => String(member.user.id) === String(auth.user?.id),
  )?.role
  const canManage = ownRole === 'OWNER' || ownRole === 'MAINTAINER'
  const options = roles
    .filter((role) => roles.indexOf(role) >= roles.indexOf(ownRole ?? 'GUEST'))
    .map((value) => ({
      value,
      label: projectRoleLabel(value),
    }))
  const users = useQuery({
    queryKey: queryKeys.projectUserSearch(projectId, keyword),
    queryFn: () => searchProjectUsers(projectId, keyword),
    enabled: canManage,
  })
  const change = useMutation({
    mutationFn: async (action: () => Promise<unknown>) => action(),
    onSuccess: () => cache.invalidateQueries({ queryKey }),
  })
  const editable = (member: ProjectMember) =>
    canManage && roles.indexOf(member.role) >= roles.indexOf(ownRole ?? 'GUEST')
  const registration = useQuery({
    queryKey: queryKeys.registrationStatus,
    queryFn: getRegistrationStatus,
  })
  const invitation = useMutation({
    mutationFn: () => createProjectInvitation(projectId, inviteRole),
  })
  const revoke = useMutation({
    mutationFn: (token: string) => revokeProjectInvitation(token),
    onSuccess: () => invitation.reset(),
  })
  const error =
    invitation.error ??
    revoke.error ??
    registration.error ??
    members.error ??
    users.error ??
    change.error
  return (
    <section className="catalog-page">
      <ProjectWorkspaceHeader projectId={projectId} activeTab="members" />
      {error ? (
        <Alert
          type="error"
          showIcon
          message={getApiErrorMessage(error, t('成员操作失败'))}
        />
      ) : null}
      {canManage ? (
        <Form
          className="member-add-form"
          form={form}
          layout="inline"
          initialValues={{ role: 'GUEST' }}
          onFinish={async (values) => {
            try {
              await change.mutateAsync(() =>
                addProjectMember(projectId, values.userId, values.role),
              )
              form.resetFields(['userId'])
              form.setFieldValue('role', 'GUEST')
              setKeyword('')
              void message.success(t('成员已添加'))
            } catch {
              // Displayed via change.error Alert
            }
          }}
          autoComplete="off"
        >
          <Form.Item
            className="member-user-item"
            label={t('添加用户')}
            name="userId"
            rules={[
              {
                required: true,
                message: t('请选择用户'),
              },
            ]}
          >
            <Select
              style={{ width: '100%' }}
              placeholder={t('搜索用户名、昵称或邮箱')}
              aria-label={t('选择已有用户')}
              showSearch
              filterOption={false}
              onSearch={setKeyword}
              onSelect={() => setKeyword('')}
              notFoundContent={users.isFetching ? t('加载中…') : t('没有可添加的用户')}
              loading={users.isFetching}
              options={(users.data?.list ?? []).filter((user) => !members.data?.list.some((member) => String(member.user.id) === String(user.id))).map((user) => ({
                value: user.id,
                label: `${user.nickname ?? user.username} (@${user.username}) ${user.email ?? ''}`,
              }))}
            />
          </Form.Item>
          <Form.Item className="member-role-item" name="role">
            <Select aria-label={t('角色')} style={{ width: '100%' }} options={options} />
          </Form.Item>
          <Button htmlType="submit" type="primary" loading={change.isPending}>
            {t('添加成员')}
          </Button>
        </Form>
      ) : null}
      {canManage && registration.data ? (
        <Space direction="vertical" size={12} className="member-invite-panel">
          <Space wrap size={12} className="member-invite-controls">
            <Select
              aria-label={t('邀请角色')}
              className="member-invite-role-select"
              value={inviteRole}
              onChange={setInviteRole}
              options={options}
            />
            <Button
              loading={invitation.isPending}
              onClick={() => invitation.mutate()}
            >
              {t('生成邀请链接')}
            </Button>
          </Space>
          {invitation.data ? (
            <Space direction="vertical" style={{ width: '100%' }}>
              <Typography.Paragraph
                className="member-invite-link"
                copyable
              >{`${window.location.origin}/#/invitations/${invitation.data.token}`}</Typography.Paragraph>
              <Typography.Text>
                {t('此链接仅可使用一次，登录或注册后需确认加入。有效期至 {{expiresAt}}。', {
                  expiresAt: formatDateTime(invitation.data.expiresAt, locale),
                })}
              </Typography.Text>
              <Button
                danger
                loading={revoke.isPending}
                onClick={() => revoke.mutate(invitation.data.token)}
              >
                {t('撤销链接')}
              </Button>
            </Space>
          ) : null}
        </Space>
      ) : null}
      <div className="table-container">
        <Table<ProjectMember>
          rowKey={(member) => String(member.user.id)}
          loading={members.isLoading}
          dataSource={members.data?.list ?? []}
          pagination={false}
          scroll={{ x: 640 }}
          columns={[
            {
              title: t('昵称'),
              render: (_, member) => member.user.nickname ?? member.user.username,
            },
            {
              title: t('用户名'),
              render: (_, member) => member.user.username,
            },
            {
              title: t('角色'),
              width: 216,
              render: (_, member) =>
                editable(member) ? (
                  <Select
                    aria-label={t('角色')}
                    className="member-table-role-select"
                    value={member.role}
                    options={options}
                    disabled={change.isPending}
                    onChange={async (role) => {
                      try {
                        await change.mutateAsync(() =>
                          updateProjectMemberRole(projectId, member.user.id, role),
                        )
                        void message.success(t('成员角色已更新'))
                      } catch {
                        // Displayed via change.error Alert
                      }
                    }}
                  />
                ) : (
                  <Tag>{projectRoleLabel(member.role)}</Tag>
                ),
            },
            {
              title: t('操作'),
              width: 120,
              render: (_, member) =>
                editable(member) ? (
                  <div className="table-actions">
                    <Popconfirm
                      title={t('确认移除此成员？')}
                      onConfirm={async () => {
                        try {
                          await change.mutateAsync(() =>
                            removeProjectMember(projectId, member.user.id),
                          )
                          void message.success(t('成员已移除'))
                        } catch {
                          // Displayed via change.error Alert
                        }
                      }}
                    >
                      <Button type="link" danger disabled={change.isPending}>
                        {t('移除')}
                      </Button>
                    </Popconfirm>
                  </div>
                ) : null,
            },
          ]}
        />
      </div>
    </section>
  )
}
