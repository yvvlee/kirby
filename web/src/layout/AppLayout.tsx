import {
  DownOutlined,
  LogoutOutlined,
  SettingOutlined,
} from '@ant-design/icons'
import { Alert, Avatar, Button, Dropdown, type MenuProps } from 'antd'
import { useState } from 'react'
import { Link, Outlet, useNavigate } from 'react-router-dom'

import { getApiErrorMessage } from '@/api/errors'
import { useAuth } from '@/auth/auth-state'
import { useTranslation } from '@/i18n'
import LanguageSwitcher from '@/i18n/LanguageSwitcher'

export default function AppLayout() {
  const { t } = useTranslation()
  const auth = useAuth()
  const navigate = useNavigate()
  const [failure, setFailure] = useState('')
  const showAdministration = auth.systemAdmin
  const displayName = auth.user?.nickname || auth.user?.username || ''
  const initial = displayName.trim().charAt(0).toUpperCase() || 'K'

  const logout = async () => {
    let error: unknown = null
    try {
      await auth.logout()
    } catch (reason: unknown) {
      error = reason
    }
    navigate('/login', { replace: true })
    if (error) setFailure(t('服务端退出失败：{{error}}', { error: getApiErrorMessage(error) }))
  }

  const userMenuItems: MenuProps['items'] = [
    {
      key: 'identity',
      disabled: true,
      label: (
        <div className="app-user-menu-header">
          <strong>{displayName}</strong>
          {auth.user?.username && auth.user.username !== displayName ? (
            <span>@{auth.user.username}</span>
          ) : null}
        </div>
      ),
    },
    { type: 'divider' as const },
    {
      key: 'logout',
      icon: <LogoutOutlined />,
      label: t('退出'),
      danger: true,
      onClick: () => void logout(),
    },
  ]

  return (
    <div className="app-shell">
      <header className="app-header">
        <Link className="app-brand" to="/">
          <span className="app-brand-mark" aria-hidden="true">
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <rect x="2" y="2" width="5" height="5" rx="1.25" fill="currentColor" />
              <rect x="9" y="2" width="5" height="5" rx="1.25" fill="currentColor" fillOpacity="0.7" />
              <rect x="2" y="9" width="5" height="5" rx="1.25" fill="currentColor" fillOpacity="0.7" />
              <rect x="9" y="9" width="5" height="5" rx="1.25" fill="currentColor" />
            </svg>
          </span>
          <span>Kirby</span>
        </Link>
        <div className="app-actions">
          <LanguageSwitcher />
          {showAdministration ? (
            <Button
              aria-label={t('系统管理')}
              type="text"
              size="small"
              className="app-nav-button"
              icon={<SettingOutlined />}
              onClick={() => navigate('/system')}
            >
              <span className="app-nav-button-label">{t('系统管理')}</span>
            </Button>
          ) : null}
          <Dropdown menu={{ items: userMenuItems }} trigger={['click']} placement="bottomRight">
            <button type="button" className="app-user-trigger" aria-label={displayName || t('退出')}>
              <Avatar size={26} className="app-user-avatar">
                {initial}
              </Avatar>
              <span className="app-user">{displayName}</span>
              <DownOutlined className="app-user-chevron" />
            </button>
          </Dropdown>
        </div>
      </header>
      {failure ? <Alert className="shell-alert" type="error" showIcon closable message={failure} onClose={() => setFailure('')} /> : null}
      <main className="app-content"><Outlet /></main>
    </div>
  )
}
