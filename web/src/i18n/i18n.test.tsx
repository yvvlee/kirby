import { afterEach, expect, it, vi } from 'vitest'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { ConfigProvider, DatePicker } from 'antd'
import enUS from 'antd/locale/en_US'
import zhCN from 'antd/locale/zh_CN'
import { AxiosHeaders } from 'axios'
import dayjs from 'dayjs'
import { createApiClient } from '@/api/client'
import { getLocale, setLocale, t, useTranslation } from './index'
import LanguageSwitcher from './LanguageSwitcher'

afterEach(() => { act(() => setLocale('zh-CN')) })

function Example() {
  const { t } = useTranslation()
  return <><LanguageSwitcher /><span>{t('全局管理')}</span><input aria-label="draft" defaultValue="" /></>
}

it('updates visible text without remounting an unsaved form and persists the language', async () => {
  render(<Example />)
  await userEvent.type(screen.getByRole('textbox', { name: 'draft' }), 'unsaved value')
  act(() => setLocale('en-US'))
  expect(screen.getByText('Administration')).toBeInTheDocument()
  expect(screen.getByRole('textbox', { name: 'draft' })).toHaveValue('unsaved value')
  expect(localStorage.getItem('kirby.locale')).toBe('en-US')
  expect(document.documentElement.lang).toBe('en-US')
  expect(document.title).toBe('Kirby Configuration Platform')
  act(() => setLocale('zh-CN'))
  expect(screen.getByText('全局管理')).toBeInTheDocument()
})

it('substitutes values without translating project names or special characters', () => {
  setLocale('en-US')
  expect(t('服务端退出失败：{{error}}', { error: '<项目>{{unknown}}' })).toBe('Server sign-out failed: <项目>{{unknown}}')
})

it('sends the current language on subsequent API calls', async () => {
  const requested: unknown[] = []
  const client = createApiClient({
    adapter: async (config) => {
      requested.push(config.headers.get('Accept-Language'))
      return {
        data: {},
        status: 200,
        statusText: 'OK',
        headers: new AxiosHeaders(),
        config,
      }
    },
  })
  setLocale('en-US')
  await client.get('/setup/status')
  setLocale('zh-CN')
  await client.get('/setup/status')
  expect(requested).toEqual(['en-US', 'zh-CN'])
  expect(getLocale()).toBe('zh-CN')
})

it('keeps raised application errors translatable without changing parameter values', async () => {
  const { localizedError } = await import('./errors')
  const error = localizedError('找不到模型: {{key}}', {
    key: '用户模型',
  }, TypeError)
  expect(error).toBeInstanceOf(TypeError)
  expect(error.message).toBe('找不到模型: 用户模型')
  setLocale('en-US')
  expect(error.message).toBe('Model not found: 用户模型')
  setLocale('zh-CN')
  expect(error.message).toBe('找不到模型: 用户模型')
})

it('localizes password rules without changing what passwords are accepted', async () => {
  const { passwordPolicyError, newPasswordRules } = await import('@/auth/password-policy')
  expect(passwordPolicyError('short')).toBe('密码长度须为 8 至 32 个字符')
  setLocale('en-US')
  expect(passwordPolicyError('short')).toBe('Password must be 8 to 32 characters long')
  expect(newPasswordRules()[0]).toMatchObject({
    message: 'Enter a password',
  })
  expect(passwordPolicyError('Abcd1234')).toBeNull()
  setLocale('zh-CN')
  expect(passwordPolicyError('Abcd1234')).toBeNull()
})

it('falls back safely when localStorage throws in restricted storage mode', async () => {
  const getItemSpy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
    throw new DOMException('Blocked', 'SecurityError')
  })
  const setItemSpy = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new DOMException('Blocked', 'SecurityError')
  })

  try {
    vi.resetModules()
    const freshI18n = await import('./index')
    expect(freshI18n.getLocale()).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(() => freshI18n.setLocale('en-US')).not.toThrow()
    expect(freshI18n.getLocale()).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
  } finally {
    getItemSpy.mockRestore()
    setItemSpy.mockRestore()
    vi.resetModules()
  }
})

function LocalizedDatePicker() {
  const { locale } = useTranslation()
  return (
    <ConfigProvider locale={locale === 'zh-CN' ? zhCN : enUS}>
      <DatePicker open defaultValue={dayjs('2026-12-17')} />
    </ConfigProvider>
  )
}

it('syncs dayjs locale so DatePicker renders Chinese months and weekdays in zh-CN and English in en-US', () => {
  render(<LocalizedDatePicker />)

  expect(dayjs.locale()).toBe('zh-cn')
  expect(screen.getByText('12月')).toBeInTheDocument()
  expect(screen.getByText('一')).toBeInTheDocument()
  expect(screen.queryByText('Dec')).not.toBeInTheDocument()
  expect(screen.queryByText('Su')).not.toBeInTheDocument()

  act(() => setLocale('en-US'))
  expect(dayjs.locale()).toBe('en')
  expect(screen.getByText('Dec')).toBeInTheDocument()
  expect(screen.getByText('Su')).toBeInTheDocument()
})
