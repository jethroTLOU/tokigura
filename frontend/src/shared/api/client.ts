import ky, { isHTTPError } from 'ky';
import { z } from 'zod';

import { API_URL } from '@/shared/config';

import { isApiError, parseHttpError } from './error';
import {
  clearAccessToken,
  emitLocalAuthEvent,
  getAccessToken,
  notifyAuthEvent,
  setAccessToken,
} from './token';

const TokenResponseSchema = z.object({
  access_token: z.string().min(1),
});

const PUBLIC_AUTH_PATHS = ['/auth/login', '/auth/register', '/auth/refresh'] as const;
const NO_REFRESH_PATHS = [...PUBLIC_AUTH_PATHS, '/auth/logout'] as const;
const REFRESH_LOCK_NAME = 'tokigura:auth:refresh';

function matchesSuffix(url: string, suffixes: readonly string[]): boolean {
  try {
    const { pathname } = new URL(url, 'http://localhost');
    return suffixes.some((suffix) => pathname.endsWith(suffix));
  } catch {
    return suffixes.some((suffix) => url.endsWith(suffix));
  }
}

function isPublicAuthUrl(url: string): boolean {
  return matchesSuffix(url, PUBLIC_AUTH_PATHS);
}

function isAuthNoRefreshUrl(url: string): boolean {
  return matchesSuffix(url, NO_REFRESH_PATHS);
}

async function withRefreshLock<T>(task: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks) {
    return navigator.locks.request(REFRESH_LOCK_NAME, task);
  }
  return task();
}

export function createApiClient(config: { prefix: string; fetch?: typeof fetch }) {
  const rawApi = ky.create({
    prefix: config.prefix,
    fetch: config.fetch,
    credentials: 'include',
    retry: 0,
    headers: {
      Accept: 'application/json',
    },
    hooks: {
      beforeError: [
        async ({ error }) => {
          if (isHTTPError(error)) {
            return parseHttpError(error);
          }
          return error;
        },
      ],
    },
  });

  let inFlightRefresh: Promise<string | null> | null = null;

  async function refreshAccessToken(): Promise<string | null> {
    if (inFlightRefresh) {
      return inFlightRefresh;
    }

    inFlightRefresh = withRefreshLock(async () => {
      const hadToken = getAccessToken() !== null;
      try {
        const data = await rawApi.post('auth/refresh').json();
        const { access_token } = TokenResponseSchema.parse(data);
        setAccessToken(access_token);
        return access_token;
      } catch (error) {
        if (isApiError(error) && (error.status === 401 || error.status === 403)) {
          clearAccessToken();
          if (hadToken) {
            emitLocalAuthEvent('logout');
            notifyAuthEvent('logout');
          }
          return null;
        }
        throw error;
      }
    }).finally(() => {
      inFlightRefresh = null;
    });

    return inFlightRefresh;
  }

  const api = ky.create({
    prefix: config.prefix,
    fetch: config.fetch,
    credentials: 'include',
    headers: {
      Accept: 'application/json',
    },
    retry: {
      limit: 1,
      shouldRetry: () => false,
    },
    hooks: {
      beforeRequest: [
        ({ request }) => {
          if (isPublicAuthUrl(request.url)) {
            return;
          }
          const token = getAccessToken();
          if (token) {
            request.headers.set('Authorization', `Bearer ${token}`);
          }
        },
      ],
      afterResponse: [
        async ({ request, response, retryCount }) => {
          if (response.status !== 401 || retryCount > 0 || isAuthNoRefreshUrl(request.url)) {
            return;
          }

          const sentAuth = request.headers.get('Authorization');
          const currentToken = getAccessToken();
          if (currentToken && sentAuth !== `Bearer ${currentToken}`) {
            return ky.retry({ delay: 0, code: 'AUTH_TOKEN_UPDATED' });
          }

          const nextToken = await refreshAccessToken();
          if (nextToken) {
            return ky.retry({ delay: 0, code: 'AUTH_REFRESHED' });
          }
        },
      ],
      beforeRetry: [
        ({ request }) => {
          const token = getAccessToken();
          if (token) {
            request.headers.set('Authorization', `Bearer ${token}`);
          }
        },
      ],
      beforeError: [
        async ({ error }) => {
          if (isHTTPError(error)) {
            return parseHttpError(error);
          }
          return error;
        },
      ],
    },
  });

  return { api, refreshAccessToken };
}

const defaultClient = createApiClient({ prefix: API_URL });

export const api = defaultClient.api;
export const refreshAccessToken = defaultClient.refreshAccessToken;
