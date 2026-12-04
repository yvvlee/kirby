import { QueryClientProvider } from '@tanstack/react-query'
import { App as AntdApp, ConfigProvider, type ThemeConfig } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import enUS from 'antd/locale/en_US'
import { useTranslation } from '@/i18n'
import type { PropsWithChildren } from 'react'

import { createQueryClient } from './query-client'
import { AuthProvider } from '@/auth/auth-context'
import { EnvironmentProvider } from '@/auth/environment-context'

const queryClient = createQueryClient()

const kirbyTheme: ThemeConfig = {
  token: {
    colorPrimary: '#2563eb',
    colorInfo: '#2563eb',
    colorSuccess: '#059669',
    colorWarning: '#d97706',
    colorError: '#dc2626',
    colorText: '#0f172a',
    colorTextSecondary: '#475569',
    colorTextTertiary: '#64748b',
    colorBgLayout: '#f8fafc',
    colorBgContainer: '#ffffff',
    colorBgElevated: '#ffffff',
    colorBorder: 'rgba(15, 23, 42, 0.12)',
    colorBorderSecondary: 'rgba(15, 23, 42, 0.08)',
    borderRadius: 8,
    borderRadiusLG: 12,
    borderRadiusSM: 6,
    controlHeight: 34,
    fontFamily: 'Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
    fontFamilyCode: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace',
    boxShadowSecondary: '0 10px 28px rgba(15, 23, 42, 0.08)',
  },
  components: {
    Button: {
      fontWeight: 500,
      primaryShadow: '0 1px 2px rgba(37, 99, 235, 0.18)',
    },
    Table: {
      headerBg: '#f8fafc',
      headerColor: '#475569',
      headerSplitColor: 'rgba(15, 23, 42, 0.06)',
      borderColor: 'rgba(15, 23, 42, 0.08)',
      rowHoverBg: '#f8fafc',
    },
    Card: {
      borderRadiusLG: 12,
    },
    Modal: {
      borderRadiusLG: 12,
    },
    Drawer: {
      paddingLG: 24,
    },
    Input: {
      activeBorderColor: '#2563eb',
      hoverBorderColor: 'rgba(15, 23, 42, 0.24)',
    },
    Select: {
      activeBorderColor: '#2563eb',
      hoverBorderColor: 'rgba(15, 23, 42, 0.24)',
    },
  },
}

/**
 * Applies one locale and unified design tokens to framework controls and application content.
 * Parameters: children contains the application routes.
 * Returns: shared application providers without remounting on locale changes.
 * Throws: provider initialization errors.
 */
export function ApplicationProviders({ children }: PropsWithChildren) {
  const { locale } = useTranslation()
  return (
    <ConfigProvider locale={locale === 'zh-CN' ? zhCN : enUS} theme={kirbyTheme}>
      <QueryClientProvider client={queryClient}>
        <AuthProvider>
          <EnvironmentProvider><AntdApp>{children}</AntdApp></EnvironmentProvider>
        </AuthProvider>
      </QueryClientProvider>
    </ConfigProvider>
  )
}
