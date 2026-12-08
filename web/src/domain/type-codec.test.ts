import { describe, expect, it } from 'vitest'

import { normalizeModel, normalizeTree, parseEditorType, stringifyEditorType, toApiType, toEditorType } from './type-codec'

describe('configuration type codec', () => {
  it('converts protobuf enum names and references in both directions', () => {
    expect(toEditorType({ baseType: 'DATETIME_RANGE' })).toEqual({ baseType: 'DatetimeRange' })
    expect(toApiType({ baseType: 'DatetimeRange' })).toEqual({ baseType: 'DATETIME_RANGE' })
    expect(toApiType({ structureKey: 'User' })).toEqual({ structureKey: 'User' })
    expect(toApiType({ enumKey: 'Status' })).toEqual({ enumKey: 'Status' })
  })

  it('normalizes models and nested trees', () => {
    expect(normalizeModel({ key: 'User', fields: [{ key: 'name', isArray: true, type: { baseType: 'STRING' } }] }).fields?.[0]).toMatchObject({ isArray: true, type: { baseType: 'String' } })
    expect(normalizeTree({ value: { key: 'root', type: { structureKey: 'User' } }, children: [{ value: { key: 'active', type: { baseType: 'BOOLEAN' } } }] }).children?.[0]?.value.type).toEqual({ baseType: 'Boolean' })
  })

  it('rejects unknown and malformed types', () => {
    expect(() => toEditorType({ baseType: 'MONEY' })).toThrow('不支持的 API 基本类型: MONEY')
    expect(() => parseEditorType('{')).toThrow('字段类型不是合法 JSON')
    expect(() => stringifyEditorType({})).toThrow('字段类型没有 baseType、structureKey 或 enumKey')
  })
})
