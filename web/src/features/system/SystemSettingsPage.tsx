import { Alert, App, Button, Form, Switch } from 'antd'
import { useEffect } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import client from '@/api/client'
import { getApiErrorMessage } from '@/api/errors'
import { queryKeys } from '@/app/query-keys'
import { useTranslation } from '@/i18n'

type Settings = {
  allowSelfRegistration: boolean
}
export default function SystemSettingsPage() {
  const { t } = useTranslation()
  const { message } = App.useApp()
  const [form] = Form.useForm<Settings>()
  const cache = useQueryClient()
  const settings = useQuery({ queryKey: queryKeys.systemSettings, queryFn: async () => (await client.get<Settings>('/admin/system-settings')).data })
  const save = useMutation({
    mutationFn: async (values: Settings) => client.put('/admin/system-settings', values),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: queryKeys.systemSettings })
      void message.success(t('设置已保存'))
    },
  })
  useEffect(() => { if (settings.data) form.setFieldsValue(settings.data) }, [settings.data, form])
  const error = settings.error ?? save.error
  return (
    <section className="management-panel">
      <header className="management-header">
        <div><h2>{t('系统设置')}</h2></div>
      </header>
      {error ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(error, t('系统设置操作失败'))} /> : null}
      <Form
        className="settings-form"
        form={form}
        layout="vertical"
        onValuesChange={() => {
          if (save.error || save.isSuccess) save.reset()
        }}
        onFinish={(values) => save.mutate(values)}
        autoComplete="off"
      >
        <Form.Item
          name="allowSelfRegistration"
          label={t('允许自行注册')}
          valuePropName="checked"
          extra={t('关闭时只能由管理员创建账号。开启后，项目管理员也可以生成邀请链接。')}
        >
          <Switch disabled={settings.isLoading} />
        </Form.Item>
        <Button type="primary" htmlType="submit" loading={save.isPending} disabled={!settings.data}>
          {t('保存设置')}
        </Button>
      </Form>
    </section>
  )
}
