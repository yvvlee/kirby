import { Suspense } from 'react'
import { Spin } from 'antd'

import { ApplicationRouter } from '@/app/router'
import { SetupGate } from '@/app/setup-gate'
import { ErrorBoundary } from '@/components/ErrorBoundary/ErrorBoundary'

export default function App() {
  return (
    <ErrorBoundary>
      <Suspense fallback={<div className="route-loading"><Spin size="large" /></div>}>
        <SetupGate><ApplicationRouter /></SetupGate>
      </Suspense>
    </ErrorBoundary>
  )
}
