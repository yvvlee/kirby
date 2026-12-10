import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createRef, StrictMode } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { setLocale } from '@/i18n'
import type { SchemaNode } from '@/domain/schema'
import SchemaForm, { type SchemaFormHandle } from './SchemaForm'

const config: SchemaNode = {
  value: {
    key: 'message',
    name: '消息',
    description: '',
    isArray: false,
    type: { baseType: 'String' },
  },
  children: [],
}

describe('SchemaForm', () => {
  it('normalizes serialized values and keeps the same form across disabled changes', async () => {
    const ref = createRef<SchemaFormHandle>()
    const { rerender } = render(
      <StrictMode>
        <SchemaForm ref={ref} config={config} value={'"old"'} />
      </StrictMode>,
    )

    await waitFor(() => expect(ref.current?.getValue()).toBe('old'))
    const initialForm = ref.current?.form
    act(() => ref.current?.setValue('"new"'))
    expect(ref.current?.getValue()).toBe('new')

    rerender(
      <StrictMode>
        <SchemaForm ref={ref} config={config} value={'"new"'} disabled />
      </StrictMode>,
    )

    await waitFor(() => expect(ref.current?.form.pattern).toBe('disabled'))
    expect(ref.current?.form).toBe(initialForm)
  })

  it('fails fast when a file field has no scoped upload component', () => {
    const fileConfig: SchemaNode = {
      ...config,
      value: { ...config.value, type: { baseType: 'File' } },
    }

    expect(() => render(<SchemaForm config={fileConfig} value={'""'} />)).toThrow(
      '文件字段需要通过 fileUploadComponent 显式注入上传组件',
    )
  })

  it('emits debounced unwrapped values via onChange on user edits without firing on initial load', async () => {
    const onChange = vi.fn()
    const user = userEvent.setup()
    render(<SchemaForm config={config} value={'"init"'} onChange={onChange} />)

    const input = await screen.findByRole('textbox')
    expect(input).toHaveValue('init')
    await new Promise((resolve) => setTimeout(resolve, 200))
    expect(onChange).not.toHaveBeenCalled()

    await user.clear(input)
    await user.type(input, 'live')
    await waitFor(() => expect(onChange).toHaveBeenCalledWith('live'))
  })

  it('keeps unsaved user edits when models or enums array references change', async () => {
    const user = userEvent.setup()
    const { rerender } = render(
      <SchemaForm config={config} value={'"saved"'} models={[]} enums={[]} />,
    )

    const input = await screen.findByRole('textbox')
    expect(input).toHaveValue('saved')

    await user.clear(input)
    await user.type(input, 'unsaved edit')
    expect(input).toHaveValue('unsaved edit')

    rerender(
      <SchemaForm
        config={config}
        value={'"saved"'}
        models={[{ key: 'Server', fields: [] }]}
        enums={[{ key: 'Mode', values: [{ label: '开', value: 'ON' }] }]}
      />,
    )

    expect(screen.getByRole('textbox')).toHaveValue('unsaved edit')
  })
})

it('keeps unsaved configuration data when the language changes', async () => {
  const ref = createRef<SchemaFormHandle>()
  render(<SchemaForm ref={ref} config={config} value={'"saved"'} />)
  await waitFor(() => expect(ref.current?.getValue()).toBe('saved'))
  const originalForm = ref.current?.form
  act(() => ref.current?.setValue('"未保存的内容"'))
  try {
    act(() => setLocale('en-US'))
    expect(ref.current?.form).toBe(originalForm)
    expect(ref.current?.getValue()).toBe('未保存的内容')
  } finally {
    act(() => setLocale('zh-CN'))
  }
})
