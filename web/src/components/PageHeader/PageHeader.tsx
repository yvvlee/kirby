import { ArrowLeftOutlined } from '@ant-design/icons'
import { Breadcrumb, Button, Tooltip } from 'antd'
import type { ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'

import { useTranslation } from '@/i18n'

export type PageHeaderBreadcrumb = {
  key?: string | undefined
  title: ReactNode
  to?: string | undefined
  onClick?: (() => void) | undefined
}

export type PageHeaderTab = {
  key: string
  label: ReactNode
  to?: string | undefined
  onClick?: (() => void) | undefined
  disabled?: boolean | undefined
}

export type PageHeaderProps = {
  breadcrumbs?: PageHeaderBreadcrumb[] | undefined
  backTo?: string | undefined
  backLabel?: string | undefined
  onBack?: (() => void) | undefined
  title: ReactNode
  titleId?: string | undefined
  titleExtra?: ReactNode | undefined
  subtitle?: ReactNode | undefined
  actions?: ReactNode | undefined
  tabs?: PageHeaderTab[] | undefined
  activeTab?: string | undefined
  className?: string | undefined
}

/**
 * Renders a consistent page header with optional breadcrumbs, back trigger, actions, and project tabs.
 * Parameters: props configures navigation, title metadata, right-side actions, and sub-navigation tabs.
 * Returns: unified page header section.
 * Throws: none.
 */
export default function PageHeader({
  breadcrumbs,
  backTo,
  backLabel,
  onBack,
  title,
  titleId,
  titleExtra,
  subtitle,
  actions,
  tabs,
  activeTab,
  className,
}: PageHeaderProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const resolvedBackLabel = backLabel ?? t('返回')

  const handleBack = () => {
    if (onBack) {
      onBack()
      return
    }
    if (backTo) {
      void navigate(backTo)
    }
  }

  return (
    <header className={className ? `page-header ${className}` : 'page-header'}>
      {breadcrumbs && breadcrumbs.length > 0 ? (
        <Breadcrumb
          className="page-header-breadcrumbs"
          items={breadcrumbs.map((item, index) => ({
            key: item.key ?? String(index),
            title: item.to ? (
              <Link
                to={item.to}
                onClick={(event) => {
                  if (!item.onClick) return
                  event.preventDefault()
                  item.onClick()
                }}
              >
                {item.title}
              </Link>
            ) : item.onClick ? (
              <button type="button" className="page-header-crumb-button" onClick={item.onClick}>
                {item.title}
              </button>
            ) : (
              item.title
            ),
          }))}
        />
      ) : null}

      <div className="page-header-main">
        <div className="page-header-heading">
          <div className="page-header-title-row">
            {backTo || onBack ? (
              <Tooltip title={resolvedBackLabel}>
                <Button
                  aria-label={resolvedBackLabel}
                  type="text"
                  icon={<ArrowLeftOutlined />}
                  onClick={handleBack}
                />
              </Tooltip>
            ) : null}
            <h1 id={titleId} className="page-header-title">
              {title}
            </h1>
            {titleExtra ? <div className="page-header-title-extra">{titleExtra}</div> : null}
          </div>
          {subtitle ? <p className="page-header-subtitle">{subtitle}</p> : null}
        </div>
        {actions ? <div className="page-header-actions">{actions}</div> : null}
      </div>

      {tabs && tabs.length > 0 ? (
        <nav className="page-header-tabs" aria-label={typeof title === 'string' ? title : undefined}>
          {tabs.map((tab) => {
            const isActive = activeTab === tab.key
            const tabClass = isActive ? 'page-header-tab active' : 'page-header-tab'
            if (tab.disabled) {
              return (
                <span key={tab.key} className={`${tabClass} disabled`} aria-disabled="true">
                  {tab.label}
                </span>
              )
            }
            if (tab.to) {
              return (
                <Link
                  key={tab.key}
                  to={tab.to}
                  className={tabClass}
                  aria-current={isActive ? 'page' : undefined}
                  onClick={(event) => {
                    if (!tab.onClick) return
                    event.preventDefault()
                    tab.onClick()
                  }}
                >
                  {tab.label}
                </Link>
              )
            }
            return (
              <button
                key={tab.key}
                type="button"
                className={tabClass}
                aria-current={isActive ? 'page' : undefined}
                onClick={tab.onClick}
              >
                {tab.label}
              </button>
            )
          })}
        </nav>
      ) : null}
    </header>
  )
}
