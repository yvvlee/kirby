import { refreshAccessTokenSession } from '@/auth/refresh-coordinator'
import {
  getAccessToken,
  getRefreshToken,
  setRefreshToken,
} from '@/auth/token'

import client, { type KirbyRequestOptions } from './client'
import type { ApiObject, User } from './types'

export type LoginCredentials = {
  identifier?: string
  username?: string
  password: string
}

export type AuthenticationReply = ApiObject & {
  accessToken: string
  refreshToken?: string
  user: User
}

export type RegistrationRequest = {
	username: string
	nickname: string
	email: string
	password: string
}

export async function register(
	request: RegistrationRequest,
): Promise<AuthenticationReply> {
	const { data } = await client.post<AuthenticationReply>('/auth/register', request, anonymousRequest)
	if (data.refreshToken) {
		setRefreshToken(data.refreshToken)
	}
	return data
}

const anonymousRequest: KirbyRequestOptions = {
  skipAuthRefresh: true,
  skipAccessToken: true,
}

export async function login(
  credentials: LoginCredentials,
): Promise<AuthenticationReply> {
  const identifier = credentials.identifier ?? credentials.username ?? ''
  const { data } = await client.post<AuthenticationReply>(
    '/auth/login',
    { username: identifier, password: credentials.password },
    anonymousRequest,
  )
  return data
}

export async function refreshSession(): Promise<AuthenticationReply> {
  const { reply } = await refreshAccessTokenSession(async () => {
    const { data } = await client.post<AuthenticationReply>(
      '/auth/refresh',
      { refreshToken: getRefreshToken() ?? '' },
      anonymousRequest,
    )
    return data
  })
  return reply as AuthenticationReply
}

export async function logout(
  accessToken: string | null = getAccessToken(),
  refreshToken: string | null = getRefreshToken(),
): Promise<void> {
  const options: KirbyRequestOptions = {
    skipAuthRefresh: true,
    skipAccessToken: true,
  }
  if (accessToken) {
    options.headers = { Authorization: `Bearer ${accessToken}` }
  }
  await client.post('/auth/logout', { refreshToken: refreshToken ?? '' }, options)
}

export async function getCurrentUser(): Promise<User> {
  const { data } = await client.get<User>('/auth/me')
  return data
}

export async function getRegistrationStatus(): Promise<boolean> {
  const { data } = await client.get<{ allowSelfRegistration?: boolean }>(
    '/auth/registration-status',
    anonymousRequest,
  )
  return Boolean(data.allowSelfRegistration)
}
