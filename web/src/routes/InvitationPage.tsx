import { Alert, Button, Space, Spin, Typography } from 'antd'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { useQueryClient } from '@tanstack/react-query'

import client, { type KirbyRequestOptions } from '@/api/client'
import { getApiErrorMessage } from '@/api/errors'
import { getRegistrationStatus } from '@/api/auth'
import type { ProjectInvitation } from '@/api/project-invitations'
import { useEnvironment } from '@/auth/environment-state'
import { useAuth } from '@/auth/auth-state'
import { useTranslation } from '@/i18n'
import LanguageSwitcher from '@/i18n/LanguageSwitcher'
import { projectRoleLabel } from '@/i18n/project-roles'
import { formatDateTime } from '@/utils/format-time'

type Invitation = Omit<ProjectInvitation, 'token'>

export default function InvitationPage() {
  const { t, locale } = useTranslation()
  const { token = '' } = useParams()
  const auth = useAuth()
  const environment = useEnvironment()
  const cache = useQueryClient()
  const navigate = useNavigate()
  const [invitation, setInvitation] = useState<Invitation | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [canRegister, setCanRegister] = useState(false)
  const path = `/invitations/${encodeURIComponent(token)}`
  const redirect = encodeURIComponent(path)

  useEffect(() => {
    let active = true
    setLoading(true)
    void client
      .get<Invitation>(path, {
        skipAccessToken: true,
        skipAuthRefresh: true,
      } as KirbyRequestOptions)
      .then(({ data }) => {
        if (active) setInvitation(data)
      })
      .catch((reason: unknown) => {
        if (active) setError(getApiErrorMessage(reason, t('邀请链接无效或已过期')))
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    void getRegistrationStatus()
      .then((allowed) => {
        if (active) setCanRegister(allowed)
      })
      .catch(() => {
        if (active) setCanRegister(false)
      })
    return () => {
      active = false
    }
  }, [path, t])

  const accept = async () => {
    setBusy(true)
    try {
      await client.post(`${path}/accept`, { token })
      await environment.loadAvailable()
      await cache.invalidateQueries()
      await navigate('/projects')
    } catch (reason: unknown) {
      setError(getApiErrorMessage(reason, t('加入失败')))
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="login-page" aria-labelledby="invitation-title">
      <section className="login-panel">
        <div className="auth-header">
          <p className="login-brand">Kirby</p>
          <LanguageSwitcher />
        </div>
        <Typography.Title id="invitation-title" level={1}>
          {t('项目邀请')}
        </Typography.Title>
        {error ? <Alert type="error" showIcon message={error} /> : null}
        {loading ? (
          <div className="auth-status-loading" role="status" aria-live="polite">
            <Spin size="small" />
            <span>{t('正在加载邀请…')}</span>
          </div>
        ) : invitation ? (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Typography.Paragraph style={{ marginBottom: 0 }}>
              {t('你将以 {{role}} 身份加入项目 {{projectName}}。', {
                role: projectRoleLabel(invitation.role),
                projectName: invitation.projectName?.trim() || String(invitation.projectID),
              })}
            </Typography.Paragraph>
            {invitation.projectDescription ? (
              <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
                {invitation.projectDescription}
              </Typography.Paragraph>
            ) : null}
            <Typography.Text type="secondary" className="tabular-nums">
              {t('有效期至 {{expiresAt}}', {
                expiresAt: formatDateTime(invitation.expiresAt, locale),
              })}
            </Typography.Text>
            {auth.authenticated ? (
              <Button
                block
                type="primary"
                loading={busy}
                onClick={() => void accept()}
              >
                {t('确认加入项目')}
              </Button>
            ) : (
              <Space wrap size="middle">
                <Link to={`/login?redirect=${redirect}`}>{t('登录后确认')}</Link>
                {canRegister ? (
                  <Link to={`/register?redirect=${redirect}`}>{t('注册后确认')}</Link>
                ) : null}
              </Space>
            )}
          </Space>
        ) : null}
      </section>
    </main>
  )
}
