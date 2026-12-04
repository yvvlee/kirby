import type { Environment } from '@/api/types'
import { useTranslation } from '@/i18n'
import { environmentTagStyle } from './environment-tag-style'

type EnvironmentTagProps = {
  environment: Environment | null
  disabled?: boolean
  className?: string
}

export default function EnvironmentTag({
  environment,
  disabled,
  className,
}: EnvironmentTagProps) {
  const { t } = useTranslation()
  const label = environment?.name ?? t('未选择环境')
  const isDisabled = disabled ?? (environment ? !environment.enabled : false)
  const classes = ['environment-tag', isDisabled ? 'is-disabled' : '', className ?? '']
    .filter(Boolean)
    .join(' ')
  return (
    <span
      className={classes}
      style={environmentTagStyle(environment)}
      title={environment?.description ?? label}
    >
      {label}
    </span>
  )
}
