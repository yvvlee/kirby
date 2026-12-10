import { LockOutlined, MailOutlined, UserOutlined } from '@ant-design/icons'
import { Alert, Button, Form, Input, Spin, Typography } from 'antd'
import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'

import { getApiErrorMessage } from '@/api/errors'
import { newPasswordRules, PASSWORD_POLICY_HINT } from '@/auth/password-policy'
import { safeRedirect } from '@/app/routing'
import { useTranslation } from '@/i18n'
import LanguageSwitcher from '@/i18n/LanguageSwitcher'
import {
  getRegistrationStatus,
  register,
  type RegistrationRequest,
} from '@/api/auth'

export default function RegisterPage() {
  const { t } = useTranslation()
  const [params] = useSearchParams()
  const redirect = safeRedirect(params.get('redirect'))
  const [checkingStatus, setCheckingStatus] = useState(true)
  const [canRegister, setCanRegister] = useState(false)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let active = true
    void getRegistrationStatus()
      .then((allowed) => {
        if (active) setCanRegister(allowed)
      })
      .catch((reason) => {
        if (active) setError(reason)
      })
      .finally(() => {
        if (active) setCheckingStatus(false)
      })
    return () => {
      active = false
    }
  }, [])

  const submit = async (
    request: RegistrationRequest & { confirmPassword: string },
  ) => {
    setError(null)
    setBusy(true)
    try {
      await register({
        username: request.username,
        nickname: request.nickname,
        email: request.email,
        password: request.password,
      })
      window.location.assign(`/#${redirect}`)
      window.location.reload()
      return
    } catch (reason: unknown) {
      setError(reason)
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="login-page" aria-labelledby="register-title">
      <section className="login-panel">
        <div className="auth-header">
          <p className="login-brand">Kirby</p>
          <LanguageSwitcher />
        </div>
        <Typography.Title id="register-title" level={1}>
          {t('注册配置管理平台')}
        </Typography.Title>
        {error ? <Alert type="error" showIcon message={getApiErrorMessage(error, t('注册失败'))} /> : null}
        {checkingStatus ? (
          <div className="auth-status-loading" role="status" aria-live="polite">
            <Spin size="small" />
            <span>{t('正在检查注册状态…')}</span>
          </div>
        ) : canRegister ? (
          <Form layout="vertical" onFinish={submit} requiredMark={false}>
            <Form.Item
              name="username"
              label={t('用户名')}
              rules={[
                { required: true, message: t('请输入用户名') },
                { max: 128, message: t('用户名不能超过 128 个字符') },
                {
                  pattern: /^[A-Za-z0-9][A-Za-z0-9_.-]*$/,
                  message: t('用户名只能包含字母、数字、点、下划线和连字符，且以字母或数字开头'),
                },
              ]}
            >
              <Input prefix={<UserOutlined />} autoComplete="username" maxLength={128} />
            </Form.Item>
            <Form.Item
              name="nickname"
              label={t('昵称')}
              rules={[
                { required: true, message: t('请输入昵称') },
                { max: 128, message: t('昵称不能超过 128 个字符') },
              ]}
            >
              <Input autoComplete="name" maxLength={128} />
            </Form.Item>
            <Form.Item
              name="email"
              label={t('邮箱')}
              rules={[
                { required: true, message: t('请输入邮箱') },
                { type: 'email', message: t('请输入有效邮箱') },
                { max: 320, message: t('邮箱不能超过 320 个字符') },
              ]}
            >
              <Input prefix={<MailOutlined />} autoComplete="email" maxLength={320} />
            </Form.Item>
            <Form.Item
              name="password"
              label={t('密码')}
              rules={newPasswordRules()}
              extra={t(PASSWORD_POLICY_HINT)}
            >
              <Input.Password
                prefix={<LockOutlined />}
                autoComplete="new-password"
              />
            </Form.Item>
            <Form.Item
              name="confirmPassword"
              label={t('确认密码')}
              dependencies={['password']}
              rules={[
                { required: true },
                ({ getFieldValue }) => ({
                  validator(_, value) {
                    return value === getFieldValue('password')
                      ? Promise.resolve()
                      : Promise.reject(new Error(t('两次密码不一致')))
                  },
                }),
              ]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
            <Button block type="primary" htmlType="submit" loading={busy}>
              {t('注册')}
            </Button>
          </Form>
        ) : (
          <Alert type="info" showIcon message={t('系统暂未开放自行注册')} />
        )}
        <div className="auth-footer">
          <Link to={`/login?redirect=${encodeURIComponent(redirect)}`}>
            {t('返回登录')}
          </Link>
        </div>
      </section>
    </main>
  )
}
