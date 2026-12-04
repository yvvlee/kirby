import { Alert, Button, Input, Modal, Space, Typography } from 'antd'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useId, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { deleteProject } from '@/api/projects'
import { getApiErrorMessage } from '@/api/errors'
import { useTranslation } from '@/i18n'
import type { Identifier } from '@/api/types'

type Props = {
  projectId: Identifier
  projectName: string
}

const projectNameMarker = '\u0000'

/**
 * Requires an exact project-name confirmation to prevent accidental deletion.
 * Parameters: props identifies the project and its saved name.
 * Returns: the danger zone and confirmation dialog.
 * Throws: none; request failures appear in the dialog.
 */
export default function ProjectDangerZone({ projectId, projectName }: Props) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [confirmation, setConfirmation] = useState('')
  const promptId = useId()
  const cache = useQueryClient()
  const navigate = useNavigate()
  const remove = useMutation({
    mutationFn: () => deleteProject(projectId),
    onSuccess: () => {
      cache.clear()
      navigate('/projects', { replace: true })
    },
  })
  const canDelete = confirmation === projectName
  const openConfirmation = () => {
    setConfirmation('')
    remove.reset()
    setOpen(true)
  }
  const promptParts = t('请输入项目名称 {{projectName}} 以确认删除。', {
    projectName: projectNameMarker,
  }).split(projectNameMarker)

  return <section className="project-danger-zone" aria-label={t('危险区')}>
    <div className="project-danger-zone-copy">
      <h3>{t('危险区')}</h3>
      <p>{t('删除项目会永久删除其环境、配置、快照、成员及 API Key，无法恢复。')}</p>
    </div>
    <Button danger className="project-danger-zone-action" onClick={openConfirmation}>
      {t('删除项目')}
    </Button>
    <Modal
      title={t('永久删除项目')}
      open={open}
      width="min(520px, calc(100vw - 32px))"
      okText={t('永久删除')}
      okButtonProps={{ danger: true, disabled: !canDelete }}
      confirmLoading={remove.isPending}
      cancelButtonProps={{ disabled: remove.isPending }}
      closable={!remove.isPending}
      maskClosable={false}
      onCancel={() => setOpen(false)}
      onOk={() => { if (canDelete) remove.mutate() }}
      destroyOnHidden
    >
      <Space direction="vertical" size="middle" style={{ width: '100%' }}>
        <p id={promptId} style={{ margin: 0 }}>
          {promptParts[0]}
          <Typography.Text code strong>{projectName}</Typography.Text>
          {promptParts.slice(1).join(projectName)}
        </p>
        <Input
          aria-label={t('确认项目名称')}
          aria-describedby={promptId}
          placeholder={projectName}
          value={confirmation}
          onChange={(event) => setConfirmation(event.target.value)}
          autoComplete="off"
          disabled={remove.isPending}
        />
        {remove.error ? (
          <Alert
            type="error"
            showIcon
            message={getApiErrorMessage(remove.error, t('删除项目失败'))}
          />
        ) : null}
      </Space>
    </Modal>
  </section>
}
