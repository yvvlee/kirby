import { localizedError } from '@/i18n/errors'
import { getApiErrorMessage } from '@/api/errors'
import type { EnumResource, ModelResource, SchemaNode } from '@/domain/schema'
import { normalizeModel, normalizeTree } from '@/domain/type-codec'
import { t } from '@/i18n'

export const SNAPSHOT_TAG_OPTIONS = Object.freeze([
  { label: '发布版本', value: 'RELEASE' },
  { label: '热修复', value: 'HOTFIX' },
  { label: '评审', value: 'REVIEW' },
  { label: '调试', value: 'DEBUG' },
  { label: '演示', value: 'DEMO' },
  { label: '复用', value: 'REUSE' },
])

const STATUS_LABELS = {
  RELEASED: '已发布',
  UNRELEASED: '未发布',
} as const

export type SnapshotStatus = keyof typeof STATUS_LABELS
export type SnapshotListItem = Record<string, unknown> & {
  status: SnapshotStatus
  tags: unknown[]
}

export function snapshotStatusLabel(status: string): string {
  const sourceLabel = STATUS_LABELS[status as SnapshotStatus]
  if (!sourceLabel) {
    throw localizedError('不支持的快照状态: {{status}}', { status })
  }
  return t(sourceLabel)
}

export function normalizeSnapshotList(reply: unknown): {
  list: SnapshotListItem[]
  page: Record<string, unknown>
} {
  if (typeof reply !== 'object' || reply === null || Array.isArray(reply)) {
    throw localizedError('快照列表响应缺少 list', {}, TypeError)
  }
  const source = reply as Record<string, unknown>
  if (!Array.isArray(source.list)) {
    throw localizedError('快照列表响应缺少 list', {}, TypeError)
  }
  if (
    typeof source.page !== 'object' ||
    source.page === null ||
    Array.isArray(source.page)
  ) {
    throw localizedError('快照列表响应缺少 page', {}, TypeError)
  }
  const list = source.list.map((snapshot) => {
    if (
      typeof snapshot !== 'object' ||
      snapshot === null ||
      Array.isArray(snapshot)
    ) {
      throw localizedError('快照列表项必须是对象', {}, TypeError)
    }
    const item = snapshot as Record<string, unknown>
    if (typeof item.status !== 'string') {
      throw localizedError('快照列表项缺少 status', {}, TypeError)
    }
    snapshotStatusLabel(item.status)
    if (!Array.isArray(item.tags)) {
      throw localizedError('快照列表项缺少 tags', {}, TypeError)
    }
    return item as SnapshotListItem
  })
  return { list, page: source.page as Record<string, unknown> }
}

export function parseSnapshotContent(content: string): unknown {
  if (content.length === 0) {
    throw localizedError('快照内容必须是非空 JSON 字符串', {}, TypeError)
  }
  try {
    return JSON.parse(content) as unknown
  } catch (error: unknown) {
    const message = error instanceof Error ? error.message : String(error)
    const localized = localizedError(
      '快照内容不是合法 JSON: {{message}}',
      { message },
      SyntaxError,
    )
    Object.defineProperty(localized, 'cause', { value: error })
    throw localized
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function isMissingSnapshotError(error: unknown): boolean {
  if (!isRecord(error) || !isRecord(error.response) || error.response.status !== 404) {
    return false
  }
  const data = isRecord(error.response.data) ? error.response.data : null
  if (!data) {
    return true
  }
  if (
    typeof data.reason === 'string' &&
    data.reason !== 'ResourceNotFound' &&
    data.reason !== 'NotFound'
  ) {
    return false
  }
  const metadata = isRecord(data.metadata) ? data.metadata : null
  const resource =
    typeof metadata?.resource === 'string'
      ? metadata.resource.trim().toLowerCase()
      : null
  return resource === null || resource === 'snapshot'
}

export type SnapshotRenderState =
  | {
      status: 'empty'
      jsonValue: unknown
    }
  | {
      status: 'ready'
      tree: SchemaNode
      models: ModelResource[]
      enums: EnumResource[]
      serializedValue: string
      jsonValue: unknown
    }
  | {
      status: 'error'
      error: string
      jsonValue: unknown
    }

function parseConfigJsonValue(serialized: string): { ok: true; value: unknown } | { ok: false; error: string } {
  if (serialized.trim().length === 0) {
    return { ok: true, value: null }
  }
  try {
    return { ok: true, value: JSON.parse(serialized) as unknown }
  } catch (error: unknown) {
    const message = error instanceof Error ? error.message : String(error)
    return { ok: false, error: t('快照配置值不是合法 JSON: {{message}}', { message }) }
  }
}

export function extractSnapshotRenderData(
  raw: unknown,
  hasSnapshot = true,
): SnapshotRenderState {
  if (!hasSnapshot || raw === null || raw === undefined) {
    return {
      status: 'empty',
      jsonValue: {},
    }
  }
  if (!isRecord(raw) || !isRecord(raw.config)) {
    return {
      status: 'error',
      error: t('快照数据缺少 config'),
      jsonValue: raw,
    }
  }

  const serializedValue =
    typeof raw.config.value === 'string' ? raw.config.value : ''
  const parsedValue = parseConfigJsonValue(serializedValue)
  const fallbackJsonValue = parsedValue.ok ? parsedValue.value : serializedValue

  if (!isRecord(raw.tree)) {
    return {
      status: 'error',
      error: t('快照数据缺少表单结构 tree'),
      jsonValue: fallbackJsonValue,
    }
  }

  let tree: SchemaNode
  try {
    tree = normalizeTree(raw.tree)
  } catch (error: unknown) {
    return {
      status: 'error',
      error: getApiErrorMessage(error, t('快照数据异常，无法渲染表单')),
      jsonValue: fallbackJsonValue,
    }
  }

  const models: ModelResource[] = []
  if (raw.structures !== undefined) {
    if (!Array.isArray(raw.structures)) {
      return {
        status: 'error',
        error: t('快照数据中的 structures 必须是数组'),
        jsonValue: fallbackJsonValue,
      }
    }
    try {
      for (const item of raw.structures) {
        models.push(normalizeModel(item))
      }
    } catch (error: unknown) {
      return {
        status: 'error',
        error: getApiErrorMessage(error, t('快照数据异常，无法渲染表单')),
        jsonValue: fallbackJsonValue,
      }
    }
  }

  const enums: EnumResource[] = []
  if (raw.enums !== undefined) {
    if (!Array.isArray(raw.enums)) {
      return {
        status: 'error',
        error: t('快照数据中的 enums 必须是数组'),
        jsonValue: fallbackJsonValue,
      }
    }
    for (const item of raw.enums) {
      if (!isRecord(item) || typeof item.key !== 'string' || !Array.isArray(item.values)) {
        return {
          status: 'error',
          error: t('快照数据中的枚举项不完整'),
          jsonValue: fallbackJsonValue,
        }
      }
      enums.push(item as EnumResource)
    }
  }

  if (!parsedValue.ok) {
    return {
      status: 'error',
      error: parsedValue.error,
      jsonValue: serializedValue,
    }
  }

  return {
    status: 'ready',
    tree,
    models,
    enums,
    serializedValue,
    jsonValue: parsedValue.value,
  }
}

export function snapshotActionError(
  error: unknown,
  action: string,
  suffix = t('当前页面已保留。'),
): string {
  if (
    typeof error === 'object' &&
    error !== null &&
    'response' in error &&
    typeof error.response === 'object' &&
    error.response !== null &&
    'status' in error.response &&
    error.response.status === 403
  ) {
    return t('没有权限{{action}}。{{suffix}}', { action, suffix })
  }
  return getApiErrorMessage(error, t('{{action}}失败', { action }))
}
