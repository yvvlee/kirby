import { expect, test } from '@playwright/test'

const field = (key, type, isArray = false) => ({
  key,
  name: key,
  description: '',
  type,
  isArray,
})
const base = (baseType) => ({ baseType })
const model = (structureKey) => ({ structureKey })

async function session(page, request) {
  const loggedIn = page.waitForResponse((r) => r.url().endsWith('/api/auth/login') && r.request().method() === 'POST')
  await page.goto('/#/login')
  await page.getByLabel('用户名').fill('admin')
  await page.getByLabel('密码', { exact: true }).fill('kirby-e2e-admin-password')
  await page.getByRole('button', { name: /登\s*录/ }).click()
  const { accessToken: token } = await (await loggedIn).json()
  await expect(page).toHaveURL(/\/projects$/)
  return async (path, data, expected = 200) => {
    const response = await request.post(`/api${path}`, {
      headers: { Authorization: `Bearer ${token}` },
      data,
    })
    const text = await response.text()
    expect(response.status(), `${path}: ${text}`).toBe(expected)
    return JSON.parse(text)
  }
}

async function createStructure(api, prefix, config, key, fields) {
  const { structure } = await api(`${prefix}/structure/create`, {
    configID: config.id,
    key,
    name: key,
  })
  return (await api(`${prefix}/structure/update`, {
    ...structure,
    fields,
  })).structure
}

async function createFixture(api) {
  const { project } = await api('/admin/projects', {
    key: 'ComplexModelTest',
    name: '复杂模型实测',
  })
  const { environment } = await api(`/admin/projects/${project.id}/environments`, {
    key: 'complex',
    name: '复杂模型测试环境',
  })
  const prefix = `/admin/environments/${environment.id}`
  let { config } = await api(`${prefix}/config/create`, {
    projectID: project.id,
    key: 'ComplexSettings',
    description: '三层模型、数组、枚举与时间字段实测',
  })
  const { enum: mode } = await api(`${prefix}/enum/create`, {
    configID: config.id,
    key: 'Mode',
    name: '运行模式',
    values: [
      { label: '开启', value: 'ON' },
      { label: '关闭', value: 'OFF' },
    ],
  })
  const address = await createStructure(api, prefix, config, 'Address', [
    field('city', base('STRING')),
    field('zip', base('INT')),
  ])
  const profile = await createStructure(api, prefix, config, 'Profile', [
    field('name', base('STRING')),
    field('address', model('Address')),
    field('scores', base('DECIMAL'), true),
    field('tags', base('STRING'), true),
  ])
  const root = await createStructure(api, prefix, config, 'Settings', [
    field('title', base('STRING')),
    field('enabled', base('BOOLEAN')),
    field('mode', { enumKey: 'Mode' }),
    field('modes', { enumKey: 'Mode' }, true),
    field('owner', model('Profile')),
    field('members', model('Profile'), true),
    field('day', base('DATE')),
    field('time', base('TIME')),
    field('at', base('DATETIME')),
    field('window', base('DATE_RANGE')),
  ])
  config = (await api(`${prefix}/config/update`, {
    id: config.id,
    description: config.description,
    type: model('Settings'),
    version: config.version,
  })).config
  const value = {
    title: '中文配置 "引号" \\ 路径 🚀',
    enabled: false,
    mode: 'ON',
    modes: ['ON', 'OFF'],
    owner: {
      name: 'Owner',
      address: { city: 'Shanghai', zip: 200000 },
      scores: [0, -1.5, 99.75],
      tags: ['标签一', 'tag-two'],
    },
    members: [
      {
        name: 'Alice',
        address: { city: 'Beijing', zip: 100000 },
        scores: [1.25],
        tags: ['first'],
      },
      {
        name: 'Bob',
        address: { city: 'Shenzhen', zip: 518000 },
        scores: [],
        tags: [],
      },
    ],
    day: '2026-12-04',
    time: '09:30:00',
    at: '2026-12-04 09:30:00',
    window: ['2026-12-01', '2026-12-31'],
  }
  config = (await api(`${prefix}/config/updateValue`, {
    id: config.id,
    version: config.version,
    value: JSON.stringify(value),
  })).config
  return { project, environment, prefix, config, mode, address, profile, root, value }
}

async function detail(api, fixture) {
  return api(`${fixture.prefix}/config/detail`, { id: fixture.config.id })
}

async function saveInBrowser(page) {
  const response = page.waitForResponse((r) => r.url().endsWith('/config/updateValue'))
  await page.getByRole('button', { name: /保存配置内容/ }).click()
  expect((await response).ok()).toBeTruthy()
  await expect(page.getByText('有未保存更改')).toHaveCount(0)
}

test('complex models survive browser editing, validation, publication and root arrays', async ({ page, request }, testInfo) => {
  test.setTimeout(120_000)
  page.setDefaultTimeout(15_000)
  const errors = []
  page.on('pageerror', (error) => errors.push(error.message))
  const api = await session(page, request)
  const fixture = await createFixture(api)
  const { prefix, project, config, address, value } = fixture
  const path = `/projects/${project.id}/configs/${config.id}`

  await test.step('edit nested values in the generated browser form and reload without data loss', async () => {
    // Start a fresh document after API fixtures update the environment list.
    await page.goto('about:blank')
    await page.goto(`/#${path}`)
    await expect(page.getByRole('heading', { name: config.key, exact: true })).toBeVisible()
    await expect(page.locator('.form-pane input[value="Shanghai"]')).toBeVisible()
    await page.locator('.form-pane input[value="Shanghai"]').fill('杭州')
    await page.locator('.form-pane input[value="Bob"]').fill('Bob Updated')
    await page.locator('.form-pane input[value="99.75"]').fill('100.5')
    value.owner.address.city = '杭州'
    value.owner.scores[2] = 100.5
    value.members[1].name = 'Bob Updated'
    await saveInBrowser(page)
    expect(JSON.parse((await detail(api, fixture)).config.value)).toEqual(value)
    await page.reload()
    await expect(page.locator('.form-pane input[value="杭州"]')).toBeVisible()
    await saveInBrowser(page)
    expect(JSON.parse((await detail(api, fixture)).config.value)).toEqual(value)
    await page.screenshot({ path: testInfo.outputPath('complex-form.png'), fullPage: true })
  })

  await test.step('create a model through the page, then reorder existing model fields', async () => {
    await page.getByRole('tab', { name: '模型定义', exact: true }).click()
    await page.getByRole('button', { name: '创建模型', exact: true }).click()
    const create = page.getByRole('dialog', { name: '创建模型', exact: true })
    await create.getByLabel('模型标识').fill('BrowserModel')
    await create.getByLabel('模型名称').fill('页面创建模型')
    await create.getByRole('button', { name: /创\s*建/, exact: true }).click()
    const drawer = page.getByRole('dialog', { name: '编辑模型', exact: true })
    await drawer.getByPlaceholder('字段标识').fill('message')
    await drawer.getByPlaceholder('字段名称').fill('消息')
    await expect(drawer.getByText('字符串', { exact: true })).toBeVisible()
    await drawer.getByRole('button', { name: /保\s*存/, exact: true }).click()
    await expect(drawer).not.toBeVisible()
    await page.getByRole('row').filter({ has: page.getByText('Address', { exact: true }).first() }).getByRole('button', { name: '编辑', exact: true }).click()
    await expect(drawer.getByPlaceholder('字段标识').first()).toHaveValue('city')
    await drawer.getByRole('button', { name: '下移字段', exact: true }).first().click()
    await expect(drawer.getByPlaceholder('字段标识').first()).toHaveValue('zip')
    const saved = page.waitForResponse((r) => r.url().endsWith('/structure/update'))
    await drawer.getByRole('button', { name: /保\s*存/, exact: true }).click()
    const updated = (await (await saved).json()).structure
    expect(updated.fields.map((item) => item.key)).toEqual(['zip', 'city'])
    fixture.address = updated
    await expect(drawer).not.toBeVisible()
  })

  await test.step('edit enum labels without losing their values', async () => {
    await page.getByRole('tab', { name: '枚举定义', exact: true }).click()
    await page.getByRole('button', { name: '编辑', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: '编辑枚举', exact: true })
    await expect(dialog.getByLabel('第 1 个枚举值')).toHaveValue('ON')
    await dialog.getByLabel('第 1 个显示文本').fill('已开启')
    const saved = page.waitForResponse((r) => r.url().endsWith('/enum/update'))
    await dialog.getByRole('button', { name: /确\s*定/, exact: true }).click()
    const reply = await (await saved).json()
    expect(reply.enum.values.map((item) => item.value)).toEqual(['ON', 'OFF'])
    expect(reply.enum.values[0].label).toBe('已开启')
    await expect(dialog).not.toBeVisible()
  })

  await test.step('reject invalid values, cyclic/missing references and deletion of referenced models', async () => {
    const current = (await detail(api, fixture)).config
    for (const invalid of [
      { ...value, mode: 'UNKNOWN' },
      { ...value, owner: { ...value.owner, address: { city: 'Bad', zip: 1.5 } } },
      { ...value, members: {} },
      { ...value, extra: true },
      { ...value, enabled: 'false' },
    ]) {
      await api(`${prefix}/config/updateValue`, {
        id: config.id,
        version: current.version,
        value: JSON.stringify(invalid),
      }, 400)
    }
    for (const type of [model('Settings'), model('MissingModel'), { enumKey: 'MissingEnum' }]) {
      await api(`${prefix}/structure/update`, {
        ...fixture.address,
        fields: [field('invalid', type)],
      }, type.structureKey === 'Settings' ? 409 : 400)
    }
    await api(`${prefix}/structure/delete`, { id: address.id }, 409)
    expect(JSON.parse((await detail(api, fixture)).config.value)).toEqual(value)
  })

  await test.step('publish and read the exact complex value using an environment API key', async () => {
    const { snapshot } = await api(`${prefix}/snapshot/create`, {
      projectID: project.id,
      configID: config.id,
      description: 'Complex model release',
      tags: ['RELEASE'],
    })
    await api(`${prefix}/snapshots/${snapshot.id}/publish`, {
      snapshotID: snapshot.id,
      version: snapshot.version,
    })
    const { secret } = await api(`${prefix}/projects/${project.id}/api-keys`, { name: 'complex-model-test' })
    const response = await request.get('/api/v1/config', {
      params: { key: config.key },
      headers: { 'X-Kirby-API-Key': secret },
    })
    expect(response.ok()).toBeTruthy()
    expect(JSON.parse((await response.json()).content)).toEqual(value)
  })

  await test.step('switch to an array of root models and preserve both populated and empty arrays', async () => {
    let current = (await detail(api, fixture)).config
    current = (await api(`${prefix}/config/update`, {
      id: config.id,
      version: current.version,
      type: model('Settings'),
      isArray: true,
    })).config
    const items = [value, { ...value, title: 'second', members: [], modes: [] }]
    await api(`${prefix}/config/updateValue`, {
      id: config.id,
      version: current.version,
      value: JSON.stringify(items),
    })
    // Start a fresh document after API fixtures update the environment list.
    await page.goto('about:blank')
    await page.goto(`/#${path}`)
    await expect(page.locator('.form-pane input[value="杭州"]')).toHaveCount(2)
    await saveInBrowser(page)
    expect(JSON.parse((await detail(api, fixture)).config.value)).toEqual(items)
    await page.screenshot({ path: testInfo.outputPath('complex-root-array.png'), fullPage: true })
  })
  expect(errors).toEqual([])
})
