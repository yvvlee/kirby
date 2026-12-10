import { Alert, Button, Skeleton } from 'antd'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import type * as Monaco from 'monaco-editor/editor/editor.api'

import { getApiErrorMessage } from '@/api/errors'
import { formatDiffValue } from '@/domain/format-diff'
import { useTranslation } from '@/i18n'
import { loadMonaco } from '@/components/MonacoEditor/monaco-runtime'

const REFINED_DIFF_OPTIONS = {
  scrollBeyondLastLine: false,
  padding: { top: 12, bottom: 12 },
  fontSize: 13,
  lineHeight: 20,
  fontFamily:
    'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
  renderLineHighlight: 'none' as const,
}

type Props = {
  leftValue: unknown
  rightValue: unknown
  leftTitle?: ReactNode
  rightTitle?: ReactNode
}

export default function DiffEditor({ leftValue, rightValue, leftTitle, rightTitle }: Props) {
  const container = useRef<HTMLDivElement | null>(null)
  const originalModel = useRef<Monaco.editor.ITextModel | null>(null)
  const modifiedModel = useRef<Monaco.editor.ITextModel | null>(null)
  const latestLeftValue = useRef(leftValue)
  const latestRightValue = useRef(rightValue)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState<unknown>(null)
  const [retryCount, setRetryCount] = useState(0)
  const { locale, t } = useTranslation()

  useEffect(() => {
    let active = true
    if (!container.current) throw new Error('DiffEditor container is missing')
    let diffEditor: Monaco.editor.IStandaloneDiffEditor | null = null
    let original: Monaco.editor.ITextModel | null = null
    let modified: Monaco.editor.ITextModel | null = null
    setLoading(true)
    setLoadError(null)
    void loadMonaco(locale).then(
      (monaco) => {
        if (!active || !container.current) return
        diffEditor = monaco.editor.createDiffEditor(container.current, {
          automaticLayout: true,
          wordWrap: 'on',
          diffWordWrap: 'on',
          folding: true,
          theme: 'vs-light',
          readOnly: true,
          bracketPairColorization: { enabled: true },
          ...REFINED_DIFF_OPTIONS,
        })
        original = monaco.editor.createModel(formatDiffValue(latestLeftValue.current), 'json')
        modified = monaco.editor.createModel(formatDiffValue(latestRightValue.current), 'json')
        originalModel.current = original
        modifiedModel.current = modified
        diffEditor.setModel({ original, modified })
        setLoading(false)
        setLoadError(null)
      },
      (error: unknown) => {
        if (active) {
          setLoading(false)
          setLoadError(error)
        }
      },
    )
    return () => {
      active = false
      diffEditor?.setModel(null)
      original?.dispose()
      modified?.dispose()
      diffEditor?.dispose()
      originalModel.current = null
      modifiedModel.current = null
    }
  }, [locale, retryCount])

  useEffect(() => {
    latestLeftValue.current = leftValue
    originalModel.current?.setValue(formatDiffValue(leftValue))
  }, [leftValue])

  useEffect(() => {
    latestRightValue.current = rightValue
    modifiedModel.current?.setValue(formatDiffValue(rightValue))
  }, [rightValue])

  const hasHeader = Boolean(leftTitle || rightTitle)

  return (
    <div className="diff-editor-frame" aria-busy={loading}>
      {hasHeader ? (
        <div className="diff-editor-header">
          <div className="diff-editor-pane-title">{leftTitle}</div>
          <div className="diff-editor-pane-title">{rightTitle}</div>
        </div>
      ) : null}
      <div className="diff-editor-body">
        {loading ? (
          <div className="diff-editor-skeleton">
            <Skeleton active title={false} paragraph={{ rows: 8 }} />
          </div>
        ) : null}
        {loadError ? (
          <Alert
            type="error"
            showIcon
            message={t('编辑器加载失败')}
            description={getApiErrorMessage(loadError, t('编辑器加载失败'))}
            action={(
              <Button size="small" onClick={() => setRetryCount((count) => count + 1)}>
                {t('重试')}
              </Button>
            )}
          />
        ) : null}
        <div ref={container} className="diff-editor" />
      </div>
    </div>
  )
}
