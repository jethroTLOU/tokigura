import { z } from 'zod';

import {
  api,
  clearAccessToken,
  getAccessToken,
  isApiError,
  notifyAuthEvent,
  refreshAccessToken,
  setAccessToken,
} from '@/shared/api';

import { type Session, SessionSchema } from '../model/schema';
import type { LoginDTO, RegisterDTO } from './types';

const TokenResponseSchema = z.object({
  access_token: z.string().min(1),
});

export async function fetchMe(): Promise<Session | null> {
  if (!getAccessToken()) {
    const token = await refreshAccessToken();
    if (!token) {
      return null;
    }
  }

  try {
    const data = await api.get('auth/me').json();
    return SessionSchema.parse(data);
  } catch (error) {
    if (isApiError(error) && error.status === 401) {
      return null;
    }
    throw error;
  }
}

export async function login(dto: LoginDTO): Promise<void> {
  const data = await api.post('auth/login', { json: dto }).json();
  const { access_token } = TokenResponseSchema.parse(data);
  setAccessToken(access_token);
  notifyAuthEvent('login');
}

export async function register(dto: RegisterDTO): Promise<void> {
  await api.post('auth/register', { json: dto });
}

export async function logout(): Promise<void> {
  try {
    await api.post('auth/logout');
  } finally {
    clearAccessToken();
    notifyAuthEvent('logout');
  }
}

export async function logoutAll(): Promise<void> {
  await api.post('auth/logout-all');
  clearAccessToken();
  notifyAuthEvent('logout');
}
