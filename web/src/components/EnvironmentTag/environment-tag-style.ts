import type { CSSProperties } from 'react'

import type { Environment } from '@/api/types'

const NEUTRAL_STYLE: CSSProperties = {
  backgroundColor: '#f1f5f9',
  borderColor: '#cbd5e1',
  color: '#475569',
}

const SEMANTIC_PALETTE: Record<'prod' | 'staging' | 'dev', CSSProperties> = {
  prod: {
    backgroundColor: '#fef2f2',
    borderColor: '#fecaca',
    color: '#b91c1c',
  },
  staging: {
    backgroundColor: '#eef2ff',
    borderColor: '#c7d2fe',
    color: '#4338ca',
  },
  dev: {
    backgroundColor: '#ecfdf5',
    borderColor: '#a7f3d0',
    color: '#047857',
  },
}

const CURATED_PALETTE: CSSProperties[] = [
  { backgroundColor: '#f0f9ff', borderColor: '#bae6fd', color: '#0369a1' },
  { backgroundColor: '#fffbeb', borderColor: '#fde68a', color: '#b45309' },
  { backgroundColor: '#f0fdfa', borderColor: '#99f6e4', color: '#0f766e' },
  { backgroundColor: '#f5f3ff', borderColor: '#ddd6fe', color: '#6d28d9' },
  { backgroundColor: '#f8fafc', borderColor: '#cbd5e1', color: '#334155' },
  { backgroundColor: '#fff7ed', borderColor: '#fed7aa', color: '#c2410c' },
  { backgroundColor: '#ecfeff', borderColor: '#a5f3fc', color: '#0e7490' },
  { backgroundColor: '#fdf2f8', borderColor: '#fbcfe8', color: '#be185d' },
]

function hash(value: string): number {
  let result = 0
  for (const character of value) {
    result = (result * 31 + (character.codePointAt(0) ?? 0)) >>> 0
  }
  return result
}

function matchSemanticRole(environment: Environment): 'prod' | 'staging' | 'dev' | null {
  const tokens = `${environment.key ?? ''} ${environment.name ?? ''}`
    .toLowerCase()
    .split(/[^a-z0-9]+/)
    .filter(Boolean)

  if (tokens.some((token) => ['prod', 'production', 'live', 'release', 'prd'].includes(token))) {
    return 'prod'
  }
  if (tokens.some((token) => ['staging', 'stage', 'pre', 'uat', 'test', 'qa'].includes(token))) {
    return 'staging'
  }
  if (tokens.some((token) => ['dev', 'development', 'local', 'sandbox'].includes(token))) {
    return 'dev'
  }
  return null
}

/**
 * Resolves a restrained low-saturation semantic style for an environment tag.
 * Parameters: environment is the target environment or null when none is selected.
 * Returns: inline CSS colors for background, border, and foreground text.
 * Throws: none.
 */
export function environmentTagStyle(
  environment: Environment | null,
): CSSProperties {
  if (!environment) return NEUTRAL_STYLE
  const semantic = matchSemanticRole(environment)
  if (semantic) return SEMANTIC_PALETTE[semantic]
  const seed = environment.key || environment.name || String(environment.id)
  return CURATED_PALETTE[hash(seed) % CURATED_PALETTE.length] ?? NEUTRAL_STYLE
}
