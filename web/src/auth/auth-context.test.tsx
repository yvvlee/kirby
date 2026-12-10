import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { StrictMode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const authApi = vi.hoisted(() => ({
  login: vi.fn(),
  logout: vi.fn(),
  refreshSession: vi.fn(),
}))
vi.mock('@/api/auth', () => authApi)

import { AuthProvider } from './auth-context'
import { useAuth } from './auth-state'
import {
  clearAccessToken,
  getAccessToken,
  startAccessTokenSession,
} from './token'

const user = {
  id: 1,
  username: 'admin',
  isSystemAdmin: true,
  version: 1,
}

function deferred<T>() {
  let resolvePromise: ((value: T) => void) | undefined
  const promise = new Promise<T>((resolve) => {
    resolvePromise = resolve
  })
  return { promise, resolve: (value: T) => resolvePromise?.(value) }
}

function AuthProbe() {
  const auth = useAuth()
  return (
    <div>
      <output aria-label="认证状态">
        {auth.initialized ? auth.user?.username ?? 'anonymous' : 'loading'}
      </output>
      <button
        type="button"
        onClick={() => void auth.login({ username: 'admin', password: 'secret' })}
      >
        登录
      </button>
      <button type="button" onClick={() => void auth.logout()}>
        退出
      </button>
      <button type="button" onClick={() => auth.expire()}>
        过期
      </button>
    </div>
  )
}

beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  clearAccessToken()
})

describe('AuthProvider', () => {
  it('deduplicates bootstrap in React Strict Mode', async () => {
    const refresh = deferred<{
      accessToken: string
      user: typeof user
    }>()
    authApi.refreshSession.mockImplementation(async () => {
      const reply = await refresh.promise
      startAccessTokenSession(reply.accessToken)
      return reply
    })

    const queryClient = new QueryClient()

    render(
      <StrictMode>
        <QueryClientProvider client={queryClient}>
          <AuthProvider>
            <AuthProbe />
          </AuthProvider>
        </QueryClientProvider>
      </StrictMode>,
    )

    expect(authApi.refreshSession).toHaveBeenCalledTimes(1)
    refresh.resolve({ accessToken: 'bootstrap-token', user })
    await waitFor(() => {
      expect(screen.getByLabelText('认证状态')).toHaveTextContent('admin')
    })
    expect(authApi.refreshSession).toHaveBeenCalledTimes(1)
    expect(getAccessToken()).toBe('bootstrap-token')
  })

  it('clears the query cache on logout and expire without re-running bootstrap', async () => {
    const queryClient = new QueryClient()
    queryClient.setQueryData(['projects'], [{ id: 1 }])
    queryClient.setQueryData(['users'], [{ id: 1 }])
    authApi.refreshSession.mockImplementation(async () => {
      startAccessTokenSession('bootstrap-token')
      return { accessToken: 'bootstrap-token', user }
    })
    authApi.logout.mockResolvedValue(undefined)

    const runner = userEvent.setup()
    render(
      <QueryClientProvider client={queryClient}>
        <AuthProvider>
          <AuthProbe />
        </AuthProvider>
      </QueryClientProvider>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText('认证状态')).toHaveTextContent('admin')
    })
    expect(authApi.refreshSession).toHaveBeenCalledTimes(1)

    await runner.click(screen.getByRole('button', { name: '退出' }))
    await waitFor(() => {
      expect(screen.getByLabelText('认证状态')).toHaveTextContent('anonymous')
    })
    expect(queryClient.getQueryData(['projects'])).toBeUndefined()
    expect(queryClient.getQueryData(['users'])).toBeUndefined()
    expect(authApi.refreshSession).toHaveBeenCalledTimes(1)

    queryClient.setQueryData(['system-settings'], { allowSelfRegistration: true })
    act(() => {
      startAccessTokenSession('second-token')
    })
    await runner.click(screen.getByRole('button', { name: '过期' }))
    expect(queryClient.getQueryData(['system-settings'])).toBeUndefined()
    expect(authApi.refreshSession).toHaveBeenCalledTimes(1)
  })
})
