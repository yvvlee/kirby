import { Button, Result } from 'antd'
import { Component, type PropsWithChildren, type ReactNode } from 'react'

import { useTranslation } from '@/i18n'

type ErrorBoundaryProps = PropsWithChildren<{
  onReload?: (() => void) | undefined
}>

type ErrorBoundaryState = {
  hasError: boolean
}

function ErrorFallback({ onReload }: { onReload?: (() => void) | undefined }) {
  const { t } = useTranslation()
  const reload = onReload ?? (() => window.location.reload())

  return (
    <Result
      status="error"
      title={t('页面出现意外错误')}
      subTitle={t('请尝试重新加载页面，如果问题持续存在请联系管理员。')}
      extra={
        <Button type="primary" onClick={reload}>
          {t('重新加载')}
        </Button>
      }
    />
  )
}

export class ErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  state: ErrorBoundaryState = { hasError: false }

  static getDerivedStateFromError(): ErrorBoundaryState {
    return { hasError: true }
  }

  render(): ReactNode {
    if (this.state.hasError) {
      return <ErrorFallback onReload={this.props.onReload} />
    }
    return this.props.children
  }
}

export default ErrorBoundary
