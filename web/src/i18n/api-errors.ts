export const apiErrorMessages: Record<string, string> = {
  '认证失败，请检查账号或密码': 'Authentication failed. Please check your credentials.',
  '认证尝试过于频繁，请稍后再试': 'Too many authentication attempts. Please try again later.',
  '请先修改密码后再继续操作': 'Password change is required before continuing.',
  '密码需包含 8 到 32 位可见 ASCII 字符，且至少包含字母、数字和符号中的两种':
    'Password must contain 8 to 32 visible ASCII characters and at least two of letters, digits, and symbols.',
  '当前未开放自主注册': 'Self-registration is currently disabled.',
  '用户名或邮箱已存在': 'Username or email already exists.',
  '管理员初始化已完成': 'Administrator setup is already complete.',
  '无法禁用或删除最后一个启用的系统管理员':
    'Cannot disable or remove the last enabled system administrator.',
  '用户数量已达到上限': 'User list exceeds the supported limit.',
  'API Key 认证失败': 'API key authentication failed.',
  '请求的资源不存在': 'The requested resource was not found.',
  '{{resource}}不存在': '{{resource}} was not found.',
  '资源标识已存在': 'The resource key already exists.',
  '{{resource}}标识已存在': '{{resource}} key already exists.',
  '数据已被其他操作修改，请刷新后重试':
    'The resource was modified by another operation. Please refresh and try again.',
  '{{resource}}已被其他操作修改，请刷新后重试':
    '{{resource}} was modified by another operation. Please refresh and try again.',
  '配置数据格式无效': 'Invalid configuration data.',
  '操作与当前配置状态冲突': 'Operation conflicts with the current configuration state.',
  '资源文件不存在': 'Asset not found.',
  '资源文件已完成上传': 'Asset upload was already completed.',
  '上传的资源文件校验失败': 'Uploaded asset failed integrity validation.',
  '对象存储服务暂不可用，请稍后重试': 'Object storage is unavailable. Please try again later.',
  '没有权限执行此操作': 'Permission denied.',
  '操作与当前状态冲突': 'Operation conflicts with the current state.',
  '请求过于频繁，请稍后再试': 'Too many requests. Please try again later.',
  '不支持此请求方法': 'Method not allowed.',
  '服务暂不可用，请稍后重试': 'Operation failed. Please try again later.',
  '环境': 'Environment',
  '项目': 'Project',
  '配置': 'Configuration',
  '结构': 'Structure',
  '枚举': 'Enum',
  '快照': 'Snapshot',
  '用户': 'User',
  '邀请': 'Invitation',
  'API 密钥': 'API Key',
}

const resourceLabels: Record<string, string> = {
  environment: '环境',
  project: '项目',
  config: '配置',
  'target config': '配置',
  structure: '结构',
  enum: '枚举',
  'config enum': '枚举',
  config_enum: '枚举',
  snapshot: '快照',
  user: '用户',
  invitation: '邀请',
  'project invitation': '邀请',
  api_key: 'API 密钥',
  'project api key': 'API 密钥',
}

type TranslateFn = (text: string, params?: Record<string, string | number>) => string

export function formatApiErrorReason(
  reason: string,
  metadata: Record<string, string> | undefined,
  translate: TranslateFn,
): string | null {
  const resourceKey = metadata?.resource?.trim().toLowerCase()
  const resourceName = resourceKey
    ? translate(resourceLabels[resourceKey] ?? metadata?.resource ?? '')
    : ''

  switch (reason) {
    case 'AuthFailed':
    case 'Unauthorized':
      return translate('认证失败，请检查账号或密码')
    case 'AuthRateLimited':
      return translate('认证尝试过于频繁，请稍后再试')
    case 'PasswordChangeRequired':
      return translate('请先修改密码后再继续操作')
    case 'PasswordPolicyViolation':
      return translate('密码需包含 8 到 32 位可见 ASCII 字符，且至少包含字母、数字和符号中的两种')
    case 'RegistrationDisabled':
      return translate('当前未开放自主注册')
    case 'UserAlreadyExists':
      return translate('用户名或邮箱已存在')
    case 'SetupAlreadyInitialized':
      return translate('管理员初始化已完成')
    case 'LastSystemAdmin':
      return translate('无法禁用或删除最后一个启用的系统管理员')
    case 'UserListLimitExceeded':
      return translate('用户数量已达到上限')
    case 'APIKeyAuthFailed':
      return translate('API Key 认证失败')
    case 'ResourceNotFound':
      return resourceName
        ? translate('{{resource}}不存在', { resource: resourceName })
        : translate('请求的资源不存在')
    case 'NotFound':
      return translate('请求的资源不存在')
    case 'ResourceKeyConflict':
      return resourceName
        ? translate('{{resource}}标识已存在', { resource: resourceName })
        : translate('资源标识已存在')
    case 'ResourceVersionConflict':
    case 'NoneRecordUpdated':
      return resourceName
        ? translate('{{resource}}已被其他操作修改，请刷新后重试', { resource: resourceName })
        : translate('数据已被其他操作修改，请刷新后重试')
    case 'InvalidConfigData':
      return translate('配置数据格式无效')
    case 'ConfigStateConflict':
      return translate('操作与当前配置状态冲突')
    case 'AssetNotFound':
      return translate('资源文件不存在')
    case 'AssetAlreadyPublished':
      return translate('资源文件已完成上传')
    case 'AssetIntegrityFailed':
      return translate('上传的资源文件校验失败')
    case 'AssetStorageUnavailable':
      return translate('对象存储服务暂不可用，请稍后重试')
    case 'Forbidden':
      return translate('没有权限执行此操作')
    case 'Conflict':
    case 'InvalidOperation':
      return translate('操作与当前状态冲突')
    case 'TooManyRequests':
      return translate('请求过于频繁，请稍后再试')
    case 'METHOD_NOT_ALLOWED':
      return translate('不支持此请求方法')
    case 'DatabaseError':
    case 'Internal':
      return translate('服务暂不可用，请稍后重试')
    default:
      return null
  }
}
