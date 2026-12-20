import { api } from '@/shared/api';

import { type Session, SessionSchema } from '../model/schema';
import type { LoginDTO, RegisterDTO } from './types';

export async function fetchMe(): Promise<Session> {
  const data = await api.get('auth/me').json();
  return SessionSchema.parse(data);
}

export async function login(dto: LoginDTO) {
  await api.post('auth/login', { json: dto });
}

export async function register(dto: RegisterDTO) {
  await api.post('auth/register', { json: dto });
}
