import { GlobalOutlined } from '@ant-design/icons'
import { Select } from 'antd'
import { setLocale, useTranslation } from './index'

type LanguageSwitcherProps = {
  className?: string
}

/**
 * Exposes the same language choice on public and authenticated pages.
 * Parameters: className adds optional layout styling.
 * Returns: the lightweight language selector.
 * Throws: none.
 */
export default function LanguageSwitcher({ className }: LanguageSwitcherProps = {}) {
  const { t, locale } = useTranslation()
  const classes = ['language-switcher', className ?? ''].filter(Boolean).join(' ')
  return (
    <Select
      data-testid="language-selector"
      aria-label={t('语言')}
      className={classes}
      variant="borderless"
      size="small"
      value={locale}
      onChange={setLocale}
      popupMatchSelectWidth={false}
      prefix={<GlobalOutlined />}
      options={[
        {
          value: 'zh-CN',
          label: '简体中文',
        },
        {
          value: 'en-US',
          label: 'English',
        },
      ]}
    />
  )
}
