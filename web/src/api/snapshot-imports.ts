import client from './client'
import { positiveId, positiveIdentifier } from './environment-resource'
import type { ApiObject, Identifier } from './types'

export type ImportConflictStrategy = 'FAIL' | 'REPLACE'

export type SnapshotImportRequest = {
  sourceEnvironmentID: Identifier
  sourceSnapshotID: Identifier
  targetProjectID: Identifier
  targetConfigID?: Identifier
  conflictStrategy: ImportConflictStrategy
  idempotencyKey: string
  description: string
  tags: unknown[]
}

function requireVersion(version: number): number {
  if (!Number.isSafeInteger(version) || version < 0) {
    throw new TypeError('version must be a non-negative integer')
  }
  return version
}

function publicationPath(
  environmentId: Identifier,
  snapshotId: Identifier,
  operation: string,
): string {
  return `/admin/environments/${positiveId(environmentId, 'environmentId')}/snapshots/${positiveId(snapshotId, 'snapshotId')}/${operation}`
}

function publicationBody(
  environmentId: Identifier,
  snapshotId: Identifier,
  version: number,
): ApiObject {
  return {
    environmentID: positiveIdentifier(environmentId, 'environmentId'),
    snapshotID: positiveIdentifier(snapshotId, 'snapshotId'),
    version: requireVersion(version),
  }
}

export async function publishSnapshot(
  environmentId: Identifier,
  snapshotId: Identifier,
  version: number,
): Promise<ApiObject> {
  const { data } = await client.post<ApiObject>(
    publicationPath(environmentId, snapshotId, 'publish'),
    publicationBody(environmentId, snapshotId, version),
  )
  return data
}

export async function unpublishSnapshot(
  environmentId: Identifier,
  snapshotId: Identifier,
  version: number,
): Promise<ApiObject> {
  const { data } = await client.post<ApiObject>(
    publicationPath(environmentId, snapshotId, 'unpublish'),
    publicationBody(environmentId, snapshotId, version),
  )
  return data
}

export async function exportSnapshot(
  sourceEnvironmentId: Identifier,
  snapshotId: Identifier,
): Promise<ApiObject> {
  const environment = positiveId(sourceEnvironmentId, 'sourceEnvironmentId')
  const snapshot = positiveId(snapshotId, 'snapshotId')
  const { data } = await client.get<ApiObject>(
    `/admin/environments/${environment}/snapshots/${snapshot}/export`,
  )
  return data
}

export function createImportIdempotencyKey(): string {
  if (typeof globalThis.crypto?.randomUUID !== 'function') {
    throw new Error('Web Crypto randomUUID is required for snapshot import')
  }
  return `kirby-import-${globalThis.crypto.randomUUID()}`
}

function importBody(
  targetEnvironmentId: Identifier,
  request: SnapshotImportRequest,
): ApiObject {
  const sourceEnvironmentId = positiveIdentifier(
    request.sourceEnvironmentID,
    'sourceEnvironmentId',
  )
  const sourceSnapshotId = positiveIdentifier(
    request.sourceSnapshotID,
    'sourceSnapshotId',
  )
  const targetProjectId = positiveIdentifier(
    request.targetProjectID,
    'targetProjectId',
  )
  if (
    request.conflictStrategy === 'REPLACE' &&
    request.targetConfigID === undefined
  ) {
    throw new TypeError('targetConfigId is required for REPLACE')
  }
  if (
    request.idempotencyKey.length < 16 ||
    request.idempotencyKey.length > 128
  ) {
    throw new TypeError('idempotencyKey must contain 16 to 128 characters')
  }
  if (request.description.length < 2 || request.description.length > 255) {
    throw new TypeError('description must contain 2 to 255 characters')
  }
  if (!Array.isArray(request.tags)) {
    throw new TypeError('snapshot import tags must be an array')
  }

  const body: ApiObject = {
    sourceEnvironmentID: sourceEnvironmentId,
    sourceSnapshotID: sourceSnapshotId,
    targetProjectID: targetProjectId,
    description: request.description,
    tags: [...request.tags],
    idempotencyKey: request.idempotencyKey,
    conflictStrategy: request.conflictStrategy,
    targetEnvironmentID: positiveIdentifier(
      targetEnvironmentId,
      'targetEnvironmentId',
    ),
  }
  if (request.targetConfigID !== undefined) {
    body.targetConfigID = positiveIdentifier(
      request.targetConfigID,
      'targetConfigId',
    )
  }
  return body
}

export async function importSnapshot(
  targetEnvironmentId: Identifier,
  request: SnapshotImportRequest,
): Promise<ApiObject> {
  const environment = positiveId(targetEnvironmentId, 'targetEnvironmentId')
  const { data } = await client.post<ApiObject>(
    `/admin/environments/${environment}/snapshot-imports`,
    importBody(targetEnvironmentId, request),
  )
  return data
}
