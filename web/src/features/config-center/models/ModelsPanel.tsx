import { ArrowDownOutlined, ArrowUpOutlined, DeleteOutlined, HolderOutlined, PlusOutlined } from '@ant-design/icons'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Checkbox, Drawer, Form, Input, Modal, Space, Table, Tooltip } from 'antd'
import { useEffect, useMemo, useState } from 'react'

import { createModel, deleteModel, updateModel } from '@/api/models'
import type { Identifier } from '@/api/types'
import { queryKeys } from '@/app/query-keys'
import { useEnvironment } from '@/auth/environment-state'
import DataTypeSelector from '@/components/DataTypeSelector/DataTypeSelector'
import { getApiErrorMessage } from '@/api/errors'
import { useTranslation } from '@/i18n'
import { localizedError } from '@/i18n/errors'
import { normalizeModel, parseEditorType, toApiType } from '@/domain/type-codec'
import { formatDateTime } from '@/utils/format-time'
import { requireModelFields, type EditorModelField } from '../editor-validation'
import { type ConfigEnum, type ConfigModel, useModelsQuery } from '../queries'

type ModelForm = { key: string; name: string; description: string; fields: EditorModelField[] }
type Props = { projectId: Identifier; configId: Identifier; enums?: ConfigEnum[]; onChanged?: () => void }

const defaultModelField = (): EditorModelField => ({
  key: '',
  name: '',
  description: '',
  isArray: false,
  type: JSON.stringify({ baseType: 'String' }),
})

const EMPTY_MODEL_FORM: ModelForm = { key: '', name: '', description: '', fields: [] }

function toEditModelForm(model: ConfigModel, initialFields: EditorModelField[] = []): ModelForm {
  const mappedFields = model.fields.map((field) => ({
    key: field.key,
    name: field.name ?? field.key,
    description: field.description ?? '',
    isArray: Boolean(field.isArray),
    type: JSON.stringify(field.type),
  }))
  return {
    key: model.key,
    name: model.name,
    description: model.description ?? '',
    fields: mappedFields.length > 0 ? mappedFields : initialFields,
  }
}

function parseDraggedIndex(raw: string | undefined): number | null {
  if (!raw || !/^\d+$/.test(raw)) return null
  return Number(raw)
}

export default function ModelsPanel({ projectId, configId, enums = [], onChanged }: Props) {
  const { t, locale } = useTranslation()
  const { message, modal } = App.useApp()
  const environment = useEnvironment()
  const queryClient = useQueryClient()
  const models = useModelsQuery(environment.currentId, projectId, configId)
  const canWrite = environment.hasPermission('structure:write')
  const [createForm] = Form.useForm<ModelForm>()
  const [editForm] = Form.useForm<ModelForm>()
  const [editing, setEditing] = useState<ConfigModel | null>(null)
  const [editInitialValues, setEditInitialValues] = useState<ModelForm | null>(null)
  const [createOpen, setCreateOpen] = useState(false)
  const [editOpen, setEditOpen] = useState(false)
  const [actionError, setActionError] = useState<unknown>(null)
  const [modalError, setModalError] = useState<unknown>(null)
  const [draggingIndex, setDraggingIndex] = useState<number | null>(null)
  const [dragOverIndex, setDragOverIndex] = useState<number | null>(null)
  const resetDragState = () => {
    setDraggingIndex(null)
    setDragOverIndex(null)
  }
  const limitedModels = useMemo(() => (models.data ?? []).filter((item) => item.id !== editing?.id), [editing?.id, models.data])
  const refresh = () => environment.currentId === null ? Promise.resolve() : queryClient.invalidateQueries({ queryKey: queryKeys.models(environment.currentId, projectId, configId) })
  const save = useMutation({
    mutationFn: (values: ModelForm) => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      if (!editing) return createModel(environment.currentId, { configID: configId, key: values.key, name: values.name, description: values.description })
      requireModelFields(values.fields)
      return updateModel(environment.currentId, {
        id: editing.id,
        key: values.key,
        name: values.name,
        description: values.description,
        version: editing.version,
        fields: values.fields.map((field) => ({ key: field.key, name: field.name, description: field.description || '', isArray: Boolean(field.isArray), type: toApiType(parseEditorType(field.type)) })),
      })
    },
    onSuccess: refresh,
  })
  const remove = useMutation({
    mutationFn: (id: Identifier) => {
      if (environment.currentId === null) throw localizedError('当前没有可用环境')
      return deleteModel(environment.currentId, id)
    },
    onSuccess: refresh,
  })

  const closeCreate = () => { setCreateOpen(false); setModalError(null); createForm.resetFields() }
  const closeEdit = () => { resetDragState(); setEditOpen(false); setEditing(null); setEditInitialValues(null); setModalError(null); editForm.resetFields() }
  const showCreate = () => {
    resetDragState()
    setActionError(null)
    setModalError(null)
    setEditing(null)
    setCreateOpen(true)
  }
  const showEdit = (model: ConfigModel, initialFields?: EditorModelField[]) => {
    resetDragState()
    setActionError(null)
    setModalError(null)
    setEditing(model)
    setEditInitialValues(toEditModelForm(model, initialFields))
    setEditOpen(true)
  }

  useEffect(() => {
    if (createOpen) {
      createForm.resetFields()
    }
  }, [createForm, createOpen])

  useEffect(() => {
    if (editOpen && editInitialValues) {
      editForm.setFieldsValue(editInitialValues)
    }
  }, [editForm, editInitialValues, editOpen])
  const submit = async (values: ModelForm) => {
    setModalError(null)
    try {
      const wasEditing = Boolean(editing)
      const reply = await save.mutateAsync(values)
      onChanged?.()
      if (!wasEditing) {
        const createdRaw = reply && typeof reply === 'object' && 'structure' in reply
          ? (reply as unknown as Record<string, unknown>).structure
          : null
        if (createdRaw && typeof createdRaw === 'object') {
          const raw = createdRaw as Record<string, unknown>
          const createdModel: ConfigModel = {
            id: raw.id as Identifier,
            key: typeof raw.key === 'string' ? raw.key : values.key,
            name: typeof raw.name === 'string' ? raw.name : values.name,
            description: typeof raw.description === 'string' ? raw.description : values.description,
            version: typeof raw.version === 'number' ? raw.version : 1,
            ...(typeof raw.updatedAt === 'string' ? { updatedAt: raw.updatedAt } : {}),
            fields: Array.isArray(raw.fields) ? (normalizeModel(raw).fields ?? []) : [],
          }
          closeCreate()
          showEdit(createdModel, [defaultModelField()])
          void message.success(t('模型已创建，可继续添加字段'))
          return
        }
        closeCreate()
        void message.success(t('模型已创建'))
        return
      }
      closeEdit()
      void message.success(t('模型已更新'))
    } catch (error: unknown) { setModalError(error) }
  }
  const confirmRemove = (model: ConfigModel) => modal.confirm({
    title: t('删除模型'), content: t('确认删除模型“{{name}}”吗？', { name: model.name }), okText: t('删除'), okButtonProps: { danger: true },
    onOk: async () => { setActionError(null); try { await remove.mutateAsync(model.id); onChanged?.(); void message.success(t('模型已删除')) } catch (error: unknown) { setActionError(error); throw error } },
  })

  return (
    <section aria-label={t('模型定义')} className="resource-panel">
      {canWrite ? <header className="resource-toolbar"><Button type="primary" size="small" onClick={showCreate}>{t('创建模型')}</Button></header> : null}
      {actionError ?? models.error ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(actionError ?? models.error, t(actionError ? '保存模型失败' : '加载模型失败'))} /> : null}
      <Table<ConfigModel> rowKey="id" loading={models.isLoading} dataSource={models.data ?? []} locale={{ emptyText: t('当前配置还没有模型') }} pagination={false} scroll={{ x: 850 }} columns={[
        { title: t('模型标识'), dataIndex: 'key', width: 160, render: (key: string) => <code className="tabular-nums">{key}</code> },
        { title: t('名称'), dataIndex: 'name', width: 160 },
        { title: t('描述'), dataIndex: 'description' },
        { title: t('字段数'), width: 90, render: (_, model) => <span className="tabular-nums">{model.fields.length}</span> },
        { title: t('更新时间'), width: 190, render: (_, model) => <span className="tabular-nums">{formatDateTime(model.updatedAt, locale)}</span> },
        ...(canWrite ? [{ title: t('操作'), width: 150, fixed: 'right' as const, render: (_: unknown, model: ConfigModel) => <div className="table-actions"><Button type="link" onClick={() => showEdit(model)}>{t('编辑')}</Button><Button type="link" danger onClick={() => confirmRemove(model)}>{t('删除')}</Button></div> }] : []),
      ]} />
      <Modal title={t('创建模型')} open={createOpen} width={560} confirmLoading={save.isPending} okText={t('创建')} onCancel={closeCreate} onOk={() => createForm.submit()} afterClose={() => createForm.resetFields()} destroyOnHidden>
        {modalError ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(modalError, t('保存模型失败'))} /> : null}
        <Form form={createForm} layout="vertical" initialValues={EMPTY_MODEL_FORM} onFinish={submit} preserve={false} autoComplete="off">
          <div className="form-grid">
            <Form.Item label={t('模型标识')} name="key" rules={[{ required: true, message: t('请输入模型标识') }, { pattern: /^[A-Za-z][A-Za-z0-9]*$/, message: t('模型标识只能包含字母和数字，且以字母开头') }]}><Input maxLength={64} autoComplete="off" /></Form.Item>
            <Form.Item label={t('模型名称')} name="name" rules={[{ required: true, message: t('请输入模型名称') }]}><Input maxLength={64} autoComplete="off" /></Form.Item>
          </div>
          <Form.Item label={t('模型描述')} name="description"><Input.TextArea rows={3} maxLength={255} showCount autoComplete="off" /></Form.Item>
        </Form>
      </Modal>
      <Drawer
        title={t('编辑模型')}
        open={editOpen}
        width="min(1040px, 100vw)"
        onClose={closeEdit}
        destroyOnHidden
        footer={
          <Space style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Button onClick={closeEdit}>{t('取消')}</Button>
            <Button type="primary" loading={save.isPending} onClick={() => editForm.submit()}>{t('保存')}</Button>
          </Space>
        }
      >
        {modalError ? <Alert className="management-alert" type="error" showIcon message={getApiErrorMessage(modalError, t('保存模型失败'))} /> : null}
        <Form form={editForm} layout="vertical" initialValues={editInitialValues ?? EMPTY_MODEL_FORM} onFinish={submit} autoComplete="off">
          <div className="form-grid">
            <Form.Item label={t('模型标识')} name="key" rules={[{ required: true, message: t('请输入模型标识') }, { pattern: /^[A-Za-z][A-Za-z0-9]*$/, message: t('模型标识只能包含字母和数字，且以字母开头') }]}><Input disabled maxLength={64} autoComplete="off" /></Form.Item>
            <Form.Item label={t('模型名称')} name="name" rules={[{ required: true, message: t('请输入模型名称') }]}><Input maxLength={64} autoComplete="off" /></Form.Item>
          </div>
          <Form.Item label={t('模型描述')} name="description"><Input.TextArea rows={2} maxLength={255} showCount autoComplete="off" /></Form.Item>
          <Form.List name="fields">
            {(fields, { add, remove: removeField, move }) => (
              <div className="editor-list">
                <div className="editor-list-header">
                  <strong>{t('字段')}</strong>
                  <Button icon={<PlusOutlined />} onClick={() => add(defaultModelField())}>{t('添加字段')}</Button>
                </div>
                {fields.length > 0 ? (
                  <div className="editor-row-headers model-field-row">
                    <span>{t('排序')}</span>
                    <span>{t('字段标识')}</span>
                    <span>{t('字段名称')}</span>
                    <span>{t('字段类型')}</span>
                    <span>{t('描述')}</span>
                    <span>{t('数组')}</span>
                    <span />
                  </div>
                ) : null}
                {fields.map((field, index) => {
                  const isDragging = draggingIndex === index
                  const isDragOver = dragOverIndex === index && draggingIndex !== index
                  const rowClassName = [
                    'editor-row',
                    'model-field-row',
                    isDragging ? 'is-dragging' : '',
                    isDragOver ? 'is-drag-over' : '',
                  ]
                    .filter(Boolean)
                    .join(' ')
                  return (
                    <div
                      className={rowClassName}
                      key={field.key}
                      onDragOver={(event) => {
                        if (draggingIndex === null) return
                        event.preventDefault()
                        if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
                        if (dragOverIndex !== index) setDragOverIndex(index)
                      }}
                      onDragLeave={(event) => {
                        if (!event.currentTarget.contains(event.relatedTarget as Node | null) && dragOverIndex === index) {
                          setDragOverIndex(null)
                        }
                      }}
                      onDrop={(event) => {
                        event.preventDefault()
                        const sourceIndex = draggingIndex ?? parseDraggedIndex(event.dataTransfer?.getData('text/plain'))
                        if (sourceIndex !== null && sourceIndex !== index && sourceIndex >= 0 && sourceIndex < fields.length) {
                          move(sourceIndex, index)
                        }
                        resetDragState()
                      }}
                      onDragEnd={resetDragState}
                    >
                      <div className="model-field-order">
                        <Tooltip title={t('拖拽排序')}>
                          <button
                            type="button"
                            className="drag-handle"
                            aria-label={t('拖拽排序')}
                            draggable
                            onDragStart={(event) => {
                              setDraggingIndex(index)
                              setDragOverIndex(index)
                              if (event.dataTransfer) {
                                event.dataTransfer.effectAllowed = 'move'
                                event.dataTransfer.setData('text/plain', String(index))
                                const row = event.currentTarget.closest('.editor-row')
                                if (row instanceof HTMLElement) {
                                  event.dataTransfer.setDragImage?.(row, 16, 16)
                                }
                              }
                            }}
                            onDragEnd={resetDragState}
                          >
                            <HolderOutlined />
                          </button>
                        </Tooltip>
                        <Space.Compact className="move-buttons">
                          <Tooltip title={t('上移字段')}><Button aria-label={t('上移字段')} icon={<ArrowUpOutlined />} disabled={index === 0} onClick={() => move(index, index - 1)} /></Tooltip>
                          <Tooltip title={t('下移字段')}><Button aria-label={t('下移字段')} icon={<ArrowDownOutlined />} disabled={index === fields.length - 1} onClick={() => move(index, index + 1)} /></Tooltip>
                        </Space.Compact>
                      </div>
                      <Form.Item name={[field.name, 'key']} rules={[{ required: true, message: t('请输入字段标识') }, { max: 64, message: t('字段标识最多 64 个字符') }, { pattern: /^[A-Za-z][A-Za-z0-9]*$/, message: t('字段标识只能包含字母和数字，且以字母开头') }]}><Input maxLength={64} placeholder={t('字段标识')} autoComplete="off" /></Form.Item>
                      <Form.Item name={[field.name, 'name']} rules={[{ required: true, message: t('请输入字段名称') }, { max: 64, message: t('字段名称最多 64 个字符') }]}><Input maxLength={64} placeholder={t('字段名称')} autoComplete="off" /></Form.Item>
                      <Form.Item name={[field.name, 'type']} rules={[{ required: true, message: t('请选择字段类型') }]}><DataTypeSelector models={models.data ?? []} limitedModels={limitedModels} enums={enums} limit /></Form.Item>
                      <Form.Item name={[field.name, 'description']} rules={[{ max: 255, message: t('描述最多 255 个字符') }]}><Input maxLength={255} placeholder={t('描述')} autoComplete="off" /></Form.Item>
                      <Form.Item name={[field.name, 'isArray']} valuePropName="checked"><Checkbox>{t('数组')}</Checkbox></Form.Item>
                      <Tooltip title={t('删除字段')}><Button aria-label={t('删除字段')} danger type="text" icon={<DeleteOutlined />} onClick={() => removeField(field.name)} /></Tooltip>
                    </div>
                  )
                })}
              </div>
            )}
          </Form.List>
        </Form>
      </Drawer>
    </section>
  )
}
