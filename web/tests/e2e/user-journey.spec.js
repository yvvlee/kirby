import { createHmac } from 'node:crypto'

import { expect, test } from '@playwright/test'

const adminCredential = 'kirby-e2e-admin-password'
const roleCredential = ['kirby', 'role', 'password'].join('-')
const testOrigin = new URL(process.env.KIRBY_LOCAL_WEB_URL || 'http://127.0.0.1:14173').origin
const signingMaterial = [
  'kirby-e2e-jwt-key-',
  '012345678901234567890123',
].join('')

function expiredAccessToken(userID) {
  const now = Math.floor(Date.now() / 1000)
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString('base64url')
  const unsigned = [
    encode({ alg: 'HS256', typ: 'JWT', kid: 'e2e-primary' }),
    encode({
      iss: 'kirby-e2e', sub: String(userID), aud: ['kirby-admin'],
      exp: now - 60, nbf: now - 120, iat: now - 120,
      jti: 'e2e-expired-access-token', sid: 'e2e-expired-session',
    }),
  ].join('.')
  const signature = createHmac('sha256', signingMaterial)
    .update(unsigned)
    .digest('base64url')
  return `${unsigned}.${signature}`
}

async function api(request, token, method, path, data) {
  const response = await request.fetch(`/api${path}`, {
    method,
    data,
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  })
  const text = await response.text()
  let body = null
  if (text) {
    try { body = JSON.parse(text) } catch { body = text }
  }
  expect(response.ok(), `${method} ${path}: ${text}`).toBeTruthy()
  return body
}

async function loginByAPI(request, username, password) {
  const response = await request.post('/api/auth/login', {
    data: { username, password },
    headers: { Origin: testOrigin },
  })
  expect(response.ok(), await response.text()).toBeTruthy()
  return response.json()
}

test('runs the standalone management and runtime journey against the real backend', async ({ page, request }) => {
  let loginReply
  const loginResponse = page.waitForResponse((response) => response.url().endsWith('/api/auth/login') && response.request().method() === 'POST')
  await page.goto('/#/login')
  await expect(page.getByRole('heading', { name: '登录配置管理平台' })).toBeVisible()
  const loginForm = page.getByRole('main')
  await loginForm.getByLabel('用户名').fill('admin')
  await loginForm.getByLabel('密码').fill(adminCredential)
  await page.getByRole('button', { name: /登\s*录/ }).click()
  loginReply = await (await loginResponse).json()
  const token = loginReply.accessToken
  expect(token).toBeTruthy()
  await expect(page.getByRole('heading', { name: '项目', exact: true })).toBeVisible()

  await page.goto('/#/projects')
  await page.getByRole('button', { name: '创建项目' }).click()
  let dialog = page.getByRole('dialog', { name: '创建项目' })
  await dialog.getByPlaceholder('例如 DemoConfig').fill('SourceProject')
  await dialog.getByLabel('项目名称').fill('Source Project')
  await dialog.getByLabel('项目描述').fill('E2E source')
  const sourceProjectSaved = page.waitForResponse((response) => response.url().endsWith('/api/admin/projects') && response.request().method() === 'POST')
  await dialog.getByRole('button', { name: /保\s*存/ }).click()
  const sourceProjectReply = await (await sourceProjectSaved).json()
  const targetProjectReply = await api(request, token, 'POST', '/admin/projects', {
    key: 'TargetProject', name: 'Target Project', description: 'E2E target',
  })
  const sourceProject = sourceProjectReply.project
  const targetProject = targetProjectReply.project

  await api(request, token, 'POST', `/admin/projects/${sourceProject.id}/environments`, { key: 'source', name: 'Source' })
  await api(request, token, 'POST', `/admin/projects/${targetProject.id}/environments`, { key: 'target', name: 'Target' })
  const environmentReply = await api(request, token, 'GET', '/admin/environments')
  const source = environmentReply.list.find((item) => item.key === 'source')
  const target = environmentReply.list.find((item) => item.key === 'target')
  expect(source?.id).toBeTruthy()
  expect(target?.id).toBeTruthy()

  await page.goto('/#/projects')
  // API fixture changes bypass the browser query cache; reload before reading them.
  await page.reload()
  await page.getByRole('link', { name: /Source Project/ }).click()
  await expect(page.getByRole('heading', { name: 'Source Project' })).toBeVisible()
  await expect(page.getByRole('button', { name: '创建配置' })).toBeVisible()

  let configReply = await api(request, token, 'POST', `/admin/environments/${source.id}/config/create`, {
    environmentID: source.id, projectID: sourceProject.id, key: 'Greeting', description: 'Runtime greeting',
  })
  configReply = await api(request, token, 'POST', `/admin/environments/${source.id}/config/updateValue`, {
    environmentID: source.id, id: configReply.config.id, value: '"hello from Kirby"', version: configReply.config.version,
  })

  const enumReply = await api(request, token, 'POST', `/admin/environments/${source.id}/enum/create`, {
    environmentID: source.id, configID: configReply.config.id, key: 'Mode', name: 'Mode',
    description: 'E2E enum', values: [{ label: 'Enabled', value: 'ENABLED', description: '' }],
  })
  expect(enumReply.enum.key).toBe('Mode')

  const modelReply = await api(request, token, 'POST', `/admin/environments/${source.id}/structure/create`, {
    environmentID: source.id, configID: configReply.config.id, key: 'Card', name: 'Card', description: 'E2E model',
  })
  expect(modelReply.structure.key).toBe('Card')

  const assetBody = Buffer.from('asset')
  const ticket = await api(request, token, 'POST', `/admin/environments/${source.id}/projects/${sourceProject.id}/assets/presign`, {
    environmentID: source.id, projectID: sourceProject.id, filename: 'asset.txt', contentType: 'text/plain', size: assetBody.length,
  })
  expect(ticket.uploadMethod).toBe('POST')
  expect(new URL(ticket.uploadURL).origin).not.toBe(new URL(page.url()).origin)
  const upload = await page.evaluate(async ({ url, fields }) => {
    const form = new FormData()
    for (const [key, value] of Object.entries(fields)) {
      form.append(key, value)
    }
    form.append('file', new Blob(['asset'], { type: 'text/plain' }), 'asset.txt')
    const response = await fetch(url, {
      method: 'POST',
      body: form,
      credentials: 'omit',
    })
    return {
      ok: response.ok,
      body: await response.text(),
    }
  }, {
    url: ticket.uploadURL,
    fields: ticket.formFields,
  })
  expect(upload.ok, upload.body).toBeTruthy()
  const completed = await api(request, token, 'POST', `/admin/environments/${source.id}/projects/${sourceProject.id}/assets/complete`, {
    environmentID: source.id, projectID: sourceProject.id, objectKey: ticket.objectKey,
  })
  expect(completed.asset.size).toBe(String(assetBody.length))
  const assetResponse = await request.get(completed.asset.url)
  expect(assetResponse.ok(), await assetResponse.text()).toBeTruthy()
  expect(await assetResponse.body()).toEqual(assetBody)

  const snapshotReply = await api(request, token, 'POST', `/admin/environments/${source.id}/snapshot/create`, {
    environmentID: source.id, projectID: sourceProject.id, configID: configReply.config.id,
    description: 'E2E release', tags: ['RELEASE'],
  })
  const published = await api(request, token, 'POST', `/admin/environments/${source.id}/snapshots/${snapshotReply.snapshot.id}/publish`, {
    environmentID: source.id, snapshotID: snapshotReply.snapshot.id, version: snapshotReply.snapshot.version,
  })
  expect(published.snapshot.status).toBe('RELEASED')

  const keyReply = await api(request, token, 'POST', `/admin/environments/${source.id}/projects/${sourceProject.id}/api-keys`, {
    environmentID: source.id, projectID: sourceProject.id, name: 'e2e',
  })
  expect(keyReply.secret).toMatch(/^[A-Za-z0-9_-]{43}$/)
  const runtime = await request.get('/api/v1/config', {
    params: { key: configReply.config.key },
    headers: { 'X-Kirby-API-Key': keyReply.secret },
  })
  expect(runtime.ok(), await runtime.text()).toBeTruthy()
  expect((await runtime.json()).content).toBe('"hello from Kirby"')

  const imported = await api(request, token, 'POST', `/admin/environments/${target.id}/snapshot-imports`, {
    targetEnvironmentID: target.id, sourceEnvironmentID: source.id,
    sourceSnapshotID: snapshotReply.snapshot.id, targetProjectID: targetProject.id,
    description: 'Imported by E2E', tags: ['REUSE'], idempotencyKey: 'kirby-e2e-import-0001', conflictStrategy: 'FAIL',
  })
  const replayed = await api(request, token, 'POST', `/admin/environments/${target.id}/snapshot-imports`, {
    targetEnvironmentID: target.id, sourceEnvironmentID: source.id,
    sourceSnapshotID: snapshotReply.snapshot.id, targetProjectID: targetProject.id,
    description: 'Imported by E2E', tags: ['REUSE'], idempotencyKey: 'kirby-e2e-import-0001', conflictStrategy: 'FAIL',
  })
  expect(imported.snapshot.id).toBe(replayed.snapshot.id)
  expect(replayed.replayed).toBe(true)

  const rotated = await api(request, token, 'POST', `/admin/environments/${source.id}/projects/${sourceProject.id}/api-keys/${keyReply.apiKey.id}/rotate`, {
    environmentID: source.id, projectID: sourceProject.id, keyID: keyReply.apiKey.id,
  })
  expect(rotated.secret).not.toBe(keyReply.secret)
  const oldKeyResponse = await request.get('/api/v1/config', {
    params: { key: configReply.config.key }, headers: { 'X-Kirby-API-Key': keyReply.secret },
  })
  expect(oldKeyResponse.status()).toBe(401)

  const listedKeys = await api(request, token, 'GET', `/admin/environments/${source.id}/projects/${sourceProject.id}/api-keys`)
  expect(JSON.stringify(listedKeys)).not.toContain(rotated.secret)

  for (const [roleId, roleName, expectedPermission] of [
    ['GUEST', 'viewer', 'project:read'], ['MEMBER', 'editor', 'config:write'],
    ['MAINTAINER', 'publisher', 'snapshot:publish'], ['OWNER', 'environment-admin', 'project:api_key:manage'],
  ]) {
    const userReply = await api(request, token, 'POST', '/admin/users', {
      username: `e2e-${roleName}`, nickname: roleName, email: `e2e-${roleName}@example.test`, password: roleCredential, isSystemAdmin: false,
    })
    await api(request, token, 'POST', `/admin/projects/${sourceProject.id}/members`, {
      userID: userReply.user.id, role: roleId,
    })
    const roleLogin = await loginByAPI(request, `e2e-${roleName}`, roleCredential)
    const permissions = await api(request, roleLogin.accessToken, 'GET', `/admin/environments/${source.id}/my-permissions`)
    expect(permissions.permissions).toContain(expectedPermission)
    expect(permissions.permissions.includes('system:user:manage')).toBe(false)
  }

  let refreshCount = 0
  page.on('response', (response) => {
    if (response.url().endsWith('/api/auth/refresh')) refreshCount += 1
  })

  let expiredTokenInjected = false
  await page.route('**/api/admin/**', async (route) => {
    if (expiredTokenInjected) {
      await route.continue()
      return
    }
    expiredTokenInjected = true
    await route.continue({
      headers: {
        ...route.request().headers(),
        authorization: `Bearer ${expiredAccessToken(loginReply.user.id)}`,
      },
    })
  })

  await page.getByRole('button', { name: '返回项目', exact: true }).click()
  await page.getByRole('link', { name: /Target Project/ }).click()
  await expect(page.getByRole('heading', { name: 'Target Project', exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Source Project', exact: true })).not.toBeVisible()
  await page.unroute('**/api/admin/**')
  expect(expiredTokenInjected).toBe(true)
  expect(refreshCount).toBe(1)
})
