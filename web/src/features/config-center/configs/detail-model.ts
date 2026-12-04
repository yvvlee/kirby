import { localizedError } from '@/i18n/errors'

export type SaveShortcut = {
  label: string
  ariaKeyShortcuts: string
}

export type NavigatorPlatformInfo = {
  userAgentData?: { platform?: string } | null
  platform?: string
  userAgent?: string
  maxTouchPoints?: number
}

const MAC_SAVE_SHORTCUT: SaveShortcut = { label: '⌘S', ariaKeyShortcuts: 'Meta+S' }
const CTRL_SAVE_SHORTCUT: SaveShortcut = { label: 'Ctrl+S', ariaKeyShortcuts: 'Control+S' }

const ANDROID_PATTERN = /\bandroid\b/i
const CHROME_OS_PATTERN = /\b(?:cros|chrome\s*os|chromium\s*os)\b/i
const IOS_PATTERN = /\b(?:iphone|ipad|ipod|ios)\b/i
const WINDOWS_PHONE_PATTERN = /\bwindows\s*phone\b/i
const MAC_PATTERN = /\bmac(?:os|intosh|intel|ppc|68k)?\b/i
const WINDOWS_PATTERN = /\bwin(?:dows|32|64|16|nt)?\b/i
const LINUX_PATTERN = /\blinux\b/i

export function getSaveShortcut(
  nav: NavigatorPlatformInfo | null | undefined = typeof navigator !== 'undefined' ? navigator : undefined,
): SaveShortcut | null {
  if (!nav) return null

  const uaPlatform = (nav.userAgentData?.platform ?? '').trim()
  const platform = (nav.platform ?? '').trim()
  const userAgent = (nav.userAgent ?? '').trim()
  const maxTouchPoints = typeof nav.maxTouchPoints === 'number' ? nav.maxTouchPoints : 0

  if (
    ANDROID_PATTERN.test(uaPlatform) ||
    ANDROID_PATTERN.test(platform) ||
    ANDROID_PATTERN.test(userAgent) ||
    CHROME_OS_PATTERN.test(uaPlatform) ||
    CHROME_OS_PATTERN.test(platform) ||
    CHROME_OS_PATTERN.test(userAgent) ||
    IOS_PATTERN.test(uaPlatform) ||
    IOS_PATTERN.test(platform) ||
    IOS_PATTERN.test(userAgent) ||
    WINDOWS_PHONE_PATTERN.test(uaPlatform) ||
    WINDOWS_PHONE_PATTERN.test(platform) ||
    WINDOWS_PHONE_PATTERN.test(userAgent)
  ) {
    return null
  }

  // iPadOS Safari in desktop mode reports MacIntel with multi-touch support.
  if (
    maxTouchPoints > 1 &&
    (MAC_PATTERN.test(platform) || MAC_PATTERN.test(uaPlatform) || MAC_PATTERN.test(userAgent))
  ) {
    return null
  }

  const candidate = uaPlatform || platform || userAgent
  if (!candidate) return null

  if (MAC_PATTERN.test(candidate)) return MAC_SAVE_SHORTCUT
  if (WINDOWS_PATTERN.test(candidate)) return CTRL_SAVE_SHORTCUT
  if (LINUX_PATTERN.test(candidate)) return CTRL_SAVE_SHORTCUT

  return null
}

export function formatConfigJSON(value: string): string {
  if (value === '') return ''
  if (typeof value !== 'string') throw localizedError('配置值必须是 JSON 字符串', {}, TypeError)
  try {
    return JSON.stringify(JSON.parse(value), null, 2)
  } catch (error: unknown) {
    if (!(error instanceof SyntaxError)) throw error
    const localized = localizedError(
      '配置内容不是合法 JSON: {{message}}',
      { message: error.message },
      SyntaxError,
    )
    Object.defineProperty(localized, 'cause', { value: error })
    throw localized
  }
}
