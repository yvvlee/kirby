import { Skeleton } from 'antd'
import { useEffect, useRef, useState } from 'react'
import type * as Monaco from 'monaco-editor/editor/editor.api'

import { useTranslation } from '@/i18n'
import { loadMonaco } from './monaco-runtime'

const REFINED_MONACO_OPTIONS = {
  scrollBeyondLastLine: false,
  padding: { top: 12, bottom: 12 },
  fontSize: 13,
  lineHeight: 20,
  fontFamily:
    'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
} as const

type Props = {
  value?: string
  disabled?: boolean
  language?: string
  onChange?: (value: string) => void
}

export default function MonacoEditor({
  value = '',
  disabled = false,
  language = 'json',
  onChange,
}: Props) {
  const container = useRef<HTMLDivElement | null>(null)
  const editor = useRef<Monaco.editor.IStandaloneCodeEditor | null>(null)
  const onChangeRef = useRef(onChange)
  const currentValue = useRef(value)
  const disabledRef = useRef(disabled)
  const [loading, setLoading] = useState(true)
  const { locale } = useTranslation()
  disabledRef.current = disabled

  useEffect(() => {
    onChangeRef.current = onChange
  }, [onChange])

  useEffect(() => {
    let active = true
    let disposeSubscription: (() => void) | null = null
    if (!container.current) throw new Error('MonacoEditor container is missing')
    setLoading(true)
    void loadMonaco(locale).then(
      (monaco) => {
        if (!active || !container.current) return
        const instance = monaco.editor.create(container.current, {
          value: currentValue.current,
          language,
          automaticLayout: true,
          minimap: { enabled: false },
          ...REFINED_MONACO_OPTIONS,
          readOnly: disabledRef.current,
          renderLineHighlight: disabledRef.current ? 'none' : 'line',
        })
        editor.current = instance
        setLoading(false)
        const subscription = instance.onDidChangeModelContent(() => {
          const nextValue = instance.getValue()
          currentValue.current = nextValue
          onChangeRef.current?.(nextValue)
        })
        disposeSubscription = () => subscription.dispose()
      },
      () => {
        if (active) setLoading(false)
      },
    )
    return () => {
      active = false
      disposeSubscription?.()
      editor.current?.dispose()
      editor.current = null
    }
  }, [language, locale])

  useEffect(() => {
    const instance = editor.current
    currentValue.current = value
    if (instance && instance.getValue() !== value) instance.setValue(value)
  }, [value])

  useEffect(() => {
    editor.current?.updateOptions({
      readOnly: disabled,
      renderLineHighlight: disabled ? 'none' : 'line',
    })
  }, [disabled])

  return (
    <div className="monaco-editor-shell" aria-busy={loading}>
      {loading ? (
        <div className="monaco-editor-skeleton">
          <Skeleton active title={false} paragraph={{ rows: 8 }} />
        </div>
      ) : null}
      <div ref={container} className="monaco-editor-container" />
    </div>
  )
}
