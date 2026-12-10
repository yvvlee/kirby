import { ArrowLeftOutlined } from '@ant-design/icons'
import { Button, Spin } from 'antd'
import { Suspense } from 'react'
import { Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom'

import { useAuth } from '@/auth/auth-state'
import PageHeader from '@/components/PageHeader/PageHeader'
import { useTranslation } from '@/i18n'

export default function SystemLayout() {
  const { t } = useTranslation()
  const auth = useAuth()
  const location = useLocation()
  const navigate = useNavigate()
  if (!auth.systemAdmin) return <Navigate to="/403" replace />

  const activeTab = location.pathname.startsWith('/system/settings') ? 'settings' : 'users'

  return (
    <section className="system-layout">
      <PageHeader
        title={t('系统管理')}
        actions={
          <Button
            aria-label={t('返回项目列表')}
            icon={<ArrowLeftOutlined />}
            onClick={() => navigate('/projects')}
          >
            {t('返回项目列表')}
          </Button>
        }
        tabs={[
          { key: 'users', label: t('用户管理'), to: '/system/users' },
          { key: 'settings', label: t('系统设置'), to: '/system/settings' },
        ]}
        activeTab={activeTab}
      />
      <Suspense fallback={<div className="route-loading"><Spin size="large" /></div>}>
        <Outlet />
      </Suspense>
    </section>
  )
}
