import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { setLocale } from '@/i18n'

import { ErrorBoundary } from './ErrorBoundary'

function ThrowingChild({ shouldThrow }: { shouldThrow: boolean }) {
  if (shouldThrow) {
    throw new Error('boom')
  }
  return <div>Healthy content</div>
}

afterEach(() => {
  act(() => setLocale('zh-CN'))
  vi.restoreAllMocks()
})

describe('ErrorBoundary', () => {
  it('renders children when there is no error', () => {
    render(
      <ErrorBoundary>
        <ThrowingChild shouldThrow={false} />
      </ErrorBoundary>,
    )

    expect(screen.getByText('Healthy content')).toBeInTheDocument()
  })

  it('renders localized Result fallback and calls onReload when a child throws', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const onReload = vi.fn()
    const user = userEvent.setup()

    render(
      <ErrorBoundary onReload={onReload}>
        <ThrowingChild shouldThrow />
      </ErrorBoundary>,
    )

    expect(screen.getByText('页面出现意外错误')).toBeInTheDocument()
    expect(screen.getByText('请尝试重新加载页面，如果问题持续存在请联系管理员。')).toBeInTheDocument()

    act(() => setLocale('en-US'))
    expect(screen.getByText('Something went wrong')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Reload' }))
    expect(onReload).toHaveBeenCalledTimes(1)
  })
})
