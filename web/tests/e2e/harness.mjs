import { spawn, spawnSync } from 'node:child_process'
import { existsSync, writeFileSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { tmpdir } from 'node:os'

const webRoot = resolve(import.meta.dirname, '../..')
const repositoryRoot = resolve(webRoot, '..')
const serverRoot = join(repositoryRoot, 'server')
const publicRoot = join(webRoot, 'dist')
const configPath = join(import.meta.dirname, 'fixtures/config.e2e.yaml')
const setupMode = process.env.KIRBY_E2E_SETUP === '1'
const containerName = setupMode ? 'kirby-setup-mysql' : 'kirby-fe08-mysql'
const mysqlCredential = 'kirby-e2e-password'
const binaryPath = join(tmpdir(), `kirby-e2e-${process.pid}`)
const redisContainer = `${containerName}-redis`
const s3Container = `${containerName}-s3`
const children = new Set()
let stopping = false

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { encoding: 'utf8', ...options })
  if (result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} failed\n${result.stdout || ''}${result.stderr || ''}`)
  }
  return result
}

function ignore(command, args) {
  spawnSync(command, args, { stdio: 'ignore' })
}

async function waitFor(check, description, timeout = 180_000) {
  const deadline = Date.now() + timeout
  let lastError
  while (Date.now() < deadline) {
    try {
      if (await check()) return
    } catch (error) {
      lastError = error
    }
    await new Promise((resolveWait) => setTimeout(resolveWait, 500))
  }
  throw new Error(`timed out waiting for ${description}: ${lastError?.message || 'not ready'}`)
}

async function cleanup(exitCode = 0) {
  if (stopping) return
  stopping = true
  for (const child of children) child.kill('SIGTERM')
  ignore('docker', ['rm', '-f', containerName, s3Container, redisContainer])
  for (const path of [binaryPath]) {
    if (existsSync(path)) rmSync(path, { recursive: true, force: true })
  }
  process.exit(exitCode)
}

process.on('SIGINT', () => cleanup(130))
process.on('SIGTERM', () => cleanup(0))
process.on('uncaughtException', (error) => {
  console.error(error)
  cleanup(1)
})

ignore('docker', ['rm', '-f', containerName, s3Container, redisContainer])
const mysql = spawn('docker', [
  'run', '--rm', '--name', containerName,
  '-p', '127.0.0.1:33306:3306',
  '-e', `MYSQL_ROOT_PASSWORD=${mysqlCredential}`,
  '-e', 'MYSQL_DATABASE=kirby',
  process.env.KIRBY_E2E_MYSQL_IMAGE || 'mysql@sha256:c11782aa2a96624c1efc121768641d96954faa136d6aa82751b032d8c426ffbc',
], { stdio: ['ignore', 'inherit', 'inherit'] })
children.add(mysql)
mysql.once('exit', (code) => { if (!stopping) cleanup(code || 1) })

await waitFor(() => spawnSync('docker', [
  'exec', containerName, 'mysql', '-h127.0.0.1', '-P3306',
  '-uroot', `-p${mysqlCredential}`, '-e', 'SELECT 1',
], { stdio: 'ignore' }).status === 0, 'MySQL')

run('sh', [join(repositoryRoot, 'scripts/ci/start-minio.sh')], {
  env: {
    ...process.env,
    KIRBY_TEST_S3_CONTAINER: s3Container,
    KIRBY_TEST_S3_PORT: '19000',
  },
})

run('docker', [
  'run', '-d', '--name', redisContainer,
  '-p', '127.0.0.1:26390:6379',
  'redis:7.4.5-alpine3.21',
])
await waitFor(() => spawnSync('docker', [
  'exec', redisContainer, 'redis-cli', 'ping',
], { encoding: 'utf8' }).stdout?.trim() === 'PONG', 'Redis')

run('go', ['build', '-o', binaryPath, '.'], { cwd: serverRoot })
const backend = spawn(binaryPath, ['serve', '--web-root', publicRoot], {
  env: {
    ...process.env,
    KIRBY_CONFIG_PATH: configPath,
  },
  cwd: serverRoot,
  stdio: ['ignore', 'inherit', 'inherit'],
})
children.add(backend)
backend.once('exit', (code) => { if (!stopping) cleanup(code || 1) })
await waitFor(async () => (await fetch('http://127.0.0.1:14173/login')).ok, 'Kirby web application')
if (!setupMode) {
  const response = await fetch('http://127.0.0.1:14173/api/setup/admin', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Origin: 'http://127.0.0.1:14173',
    },
    body: JSON.stringify({
      username: 'admin',
      nickname: 'E2E Admin',
      email: 'admin@example.test',
      password: 'kirby-e2e-admin-password',
    }),
  })
  if (!response.ok) throw new Error(`Initial setup failed: ${response.status}`)
}
console.log('Kirby E2E ready at http://127.0.0.1:14173')
await new Promise(() => {})
