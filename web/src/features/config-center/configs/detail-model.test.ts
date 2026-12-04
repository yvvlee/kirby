import { describe, expect, it } from 'vitest'

import { formatConfigJSON, getSaveShortcut } from './detail-model'

describe('config detail JSON preview', () => {
  it('formats valid serialized values and preserves empty values', () => {
    expect(formatConfigJSON('{"enabled":true}')).toBe('{\n  "enabled": true\n}')
    expect(formatConfigJSON('')).toBe('')
  })

  it('rejects malformed JSON instead of hiding it', () => {
    expect(() => formatConfigJSON('{')).toThrow(SyntaxError)
  })
})

describe('getSaveShortcut', () => {
  it('returns Command+S shortcut for macOS desktop environments', () => {
    expect(
      getSaveShortcut({
        userAgentData: { platform: 'macOS' },
        platform: 'MacIntel',
        userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
        maxTouchPoints: 0,
      }),
    ).toEqual({ label: '⌘S', ariaKeyShortcuts: 'Meta+S' })

    expect(
      getSaveShortcut({
        platform: 'MacIntel',
        userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
        maxTouchPoints: 0,
      }),
    ).toEqual({ label: '⌘S', ariaKeyShortcuts: 'Meta+S' })

    expect(
      getSaveShortcut({
        userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
      }),
    ).toEqual({ label: '⌘S', ariaKeyShortcuts: 'Meta+S' })
  })

  it('returns Ctrl+S shortcut for Windows desktop environments including touchscreens', () => {
    expect(
      getSaveShortcut({
        userAgentData: { platform: 'Windows' },
        platform: 'Win32',
        userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
        maxTouchPoints: 10,
      }),
    ).toEqual({ label: 'Ctrl+S', ariaKeyShortcuts: 'Control+S' })

    expect(
      getSaveShortcut({
        platform: 'Win32',
        userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
      }),
    ).toEqual({ label: 'Ctrl+S', ariaKeyShortcuts: 'Control+S' })
  })

  it('returns Ctrl+S shortcut for Linux desktop environments', () => {
    expect(
      getSaveShortcut({
        userAgentData: { platform: 'Linux' },
        platform: 'Linux x86_64',
        userAgent: 'Mozilla/5.0 (X11; Linux x86_64)',
        maxTouchPoints: 0,
      }),
    ).toEqual({ label: 'Ctrl+S', ariaKeyShortcuts: 'Control+S' })

    expect(
      getSaveShortcut({
        platform: 'Linux x86_64',
        userAgent: 'Mozilla/5.0 (X11; Ubuntu; Linux x86_64)',
      }),
    ).toEqual({ label: 'Ctrl+S', ariaKeyShortcuts: 'Control+S' })
  })

  it('returns null for Android even when platform reports Linux armv8l', () => {
    expect(
      getSaveShortcut({
        platform: 'Linux armv8l',
        userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36',
        maxTouchPoints: 5,
      }),
    ).toBeNull()

    expect(
      getSaveShortcut({
        userAgentData: { platform: 'Android' },
        platform: 'Linux armv8l',
        userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 8)',
      }),
    ).toBeNull()
  })

  it('returns null for iOS and iPadOS including iPad desktop mode (MacIntel + maxTouchPoints > 1)', () => {
    expect(
      getSaveShortcut({
        platform: 'MacIntel',
        userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15',
        maxTouchPoints: 5,
      }),
    ).toBeNull()

    expect(
      getSaveShortcut({
        platform: 'iPhone',
        userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)',
        maxTouchPoints: 5,
      }),
    ).toBeNull()

    expect(
      getSaveShortcut({
        platform: 'iPad',
        userAgent: 'Mozilla/5.0 (iPad; CPU OS 17_0 like Mac OS X)',
        maxTouchPoints: 5,
      }),
    ).toBeNull()

    expect(
      getSaveShortcut({
        platform: 'iPod',
        userAgent: 'Mozilla/5.0 (iPod touch; CPU iPhone OS 15_0 like Mac OS X)',
        maxTouchPoints: 5,
      }),
    ).toBeNull()
  })

  it('returns null for ChromeOS', () => {
    expect(
      getSaveShortcut({
        userAgentData: { platform: 'Chrome OS' },
        platform: 'Linux x86_64',
        userAgent: 'Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36',
      }),
    ).toBeNull()

    expect(
      getSaveShortcut({
        platform: 'Linux x86_64',
        userAgent: 'Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36',
      }),
    ).toBeNull()
  })

  it('returns null for unknown, empty, or missing navigator', () => {
    expect(getSaveShortcut(null)).toBeNull()
    expect(getSaveShortcut({})).toBeNull()
    expect(getSaveShortcut({ platform: '', userAgent: '' })).toBeNull()
    expect(getSaveShortcut({ userAgentData: { platform: 'FreeBSD' }, platform: 'FreeBSD amd64' })).toBeNull()
  })
})
