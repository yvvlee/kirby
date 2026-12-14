import { Alert, Empty, Skeleton } from 'antd'
import { lazy, Suspense, type ReactNode, useMemo } from 'react'

import type { Identifier } from '@/api/types'
import { createScopedFileUpload } from '@/components/FileUpload/scoped'
import SchemaForm from '@/components/SchemaForm/SchemaForm'
import { extractSnapshotRenderData, type SnapshotRenderState } from '@/domain/snapshots'
import { useTranslation } from '@/i18n'

const DiffEditor = lazy(() => import('@/components/DiffEditor/DiffEditor'))

type Props = {
  environmentId: Identifier | null
  projectId: Identifier
  leftTitle: ReactNode
  rightTitle: ReactNode
  leftSnapshot: unknown
  rightSnapshot: unknown
  hasLeftSnapshot?: boolean
}

function formKeyOf(state: SnapshotRenderState): string {
  if (state.status !== 'ready') return state.status
  return JSON.stringify([state.tree, state.models, state.enums])
}

export default function SnapshotDiffView({
  environmentId,
  projectId,
  leftTitle,
  rightTitle,
  leftSnapshot,
  rightSnapshot,
  hasLeftSnapshot = true,
}: Props) {
  const { t } = useTranslation()
  const leftData = useMemo(
    () => extractSnapshotRenderData(leftSnapshot, hasLeftSnapshot),
    [hasLeftSnapshot, leftSnapshot],
  )
  const rightData = useMemo(
    () => extractSnapshotRenderData(rightSnapshot, true),
    [rightSnapshot],
  )
  const ScopedFileUpload = useMemo(
    () => (environmentId !== null ? createScopedFileUpload(environmentId, projectId) : undefined),
    [environmentId, projectId],
  )
  const leftFormKey = useMemo(() => formKeyOf(leftData), [leftData])
  const rightFormKey = useMemo(() => formKeyOf(rightData), [rightData])

  const renderFormPane = (side: 'left' | 'right', state: SnapshotRenderState, key: string) => {
    if (state.status === 'empty') {
      return <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={t('无当前快照')} />
    }
    if (state.status === 'error') {
      return (
        <Alert
          type="error"
          showIcon
          message={t('快照数据异常，无法渲染表单')}
          description={state.error}
        />
      )
    }
    return (
      <SchemaForm
        key={`${side}:${key}`}
        config={state.tree}
        value={state.serializedValue}
        models={state.models}
        enums={state.enums}
        {...(ScopedFileUpload ? { fileUploadComponent: ScopedFileUpload } : {})}
        disabled
      />
    )
  }

  return (
    <div className="snapshot-diff-view">
      <section className="snapshot-diff-section" aria-label={t('表单对比')}>
        <h4 className="snapshot-diff-section-title">{t('表单对比')}</h4>
        <div className="snapshot-form-diff-frame">
          <div className="snapshot-form-diff-header">
            <div className="diff-editor-pane-title">{leftTitle}</div>
            <div className="diff-editor-pane-title">{rightTitle}</div>
          </div>
          <div className="snapshot-form-diff-body">
            <div className="snapshot-form-diff-pane" data-testid="snapshot-form-left">
              {renderFormPane('left', leftData, leftFormKey)}
            </div>
            <div className="snapshot-form-diff-pane" data-testid="snapshot-form-right">
              {renderFormPane('right', rightData, rightFormKey)}
            </div>
          </div>
        </div>
      </section>

      <section className="snapshot-diff-section" aria-label={t('配置值 JSON 对比')}>
        <h4 className="snapshot-diff-section-title">{t('配置值 JSON 对比')}</h4>
        <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
          <DiffEditor
            leftTitle={leftTitle}
            rightTitle={rightTitle}
            leftValue={leftData.jsonValue}
            rightValue={rightData.jsonValue}
          />
        </Suspense>
      </section>
    </div>
  )
}
