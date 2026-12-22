import { beforeEach, describe, expect, it, vi } from 'vitest';

import { createApiClient } from './client';
import { isApiError } from './error';
import { clearAccessToken, getAccessToken, onAuthEvent, setAccessToken } from './token';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('createApiClient', () => {
  beforeEach(() => {
    clearAccessToken();
  });

  it('attaches Bearer token on protected requests and skips it on login', async () => {
    const authHeaders: Record<string, string | null> = {};
    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);
      authHeaders[pathname] = request.headers.get('Authorization');
      return jsonResponse({ ok: true });
    };

    setAccessToken('initial-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    await api.get('auth/me').json();
    await api.post('auth/login', { json: { username: 'alice', password: 'secret' } }).json();

    expect(authHeaders['/api/auth/me']).toBe('Bearer initial-token');
    expect(authHeaders['/api/auth/login']).toBeNull();
  });

  it('refreshes token on 401 and retries POST request with JSON body', async () => {
    let refreshCalls = 0;
    const receivedBodies: unknown[] = [];
    const receivedAuth: Array<string | null> = [];

    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        refreshCalls += 1;
        return jsonResponse({ access_token: 'fresh-token' });
      }

      if (pathname === '/api/items') {
        const auth = request.headers.get('Authorization');
        receivedAuth.push(auth);
        receivedBodies.push(await request.clone().json());
        if (auth === 'Bearer expired-token') {
          return jsonResponse({ code: 'AUTH_INVALID_TOKEN', message: 'expired' }, 401);
        }
        return jsonResponse({ saved: true });
      }

      return jsonResponse({}, 404);
    };

    setAccessToken('expired-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    const result = await api.post('items', { json: { title: 'hello' } }).json();

    expect(result).toEqual({ saved: true });
    expect(refreshCalls).toBe(1);
    expect(getAccessToken()).toBe('fresh-token');
    expect(receivedAuth).toEqual(['Bearer expired-token', 'Bearer fresh-token']);
    expect(receivedBodies).toEqual([{ title: 'hello' }, { title: 'hello' }]);
  });

  it('deduplicates concurrent 401 refreshes into a single request', async () => {
    let refreshCalls = 0;
    let releaseRefresh!: () => void;
    const refreshGate = new Promise<void>((resolve) => {
      releaseRefresh = resolve;
    });

    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        refreshCalls += 1;
        await refreshGate;
        return jsonResponse({ access_token: 'rotated-token' });
      }

      if (request.headers.get('Authorization') === 'Bearer old-token') {
        return jsonResponse({ code: 'AUTH_INVALID_TOKEN', message: 'expired' }, 401);
      }

      return jsonResponse({ path: pathname, auth: request.headers.get('Authorization') });
    };

    setAccessToken('old-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    const pending = Promise.all([
      api.get('one').json(),
      api.get('two').json(),
      api.get('three').json(),
    ]);

    releaseRefresh();
    const results = await pending;

    expect(refreshCalls).toBe(1);
    expect(results).toEqual([
      { path: '/api/one', auth: 'Bearer rotated-token' },
      { path: '/api/two', auth: 'Bearer rotated-token' },
      { path: '/api/three', auth: 'Bearer rotated-token' },
    ]);
  });

  it('retries staggered 401 immediately when token was already updated', async () => {
    let refreshCalls = 0;
    let attempt = 0;

    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        refreshCalls += 1;
        return jsonResponse({ access_token: 'should-not-happen' });
      }

      attempt += 1;
      if (attempt === 1) {
        setAccessToken('already-fresh');
        return jsonResponse({ code: 'AUTH_INVALID_TOKEN', message: 'expired' }, 401);
      }

      return jsonResponse({ auth: request.headers.get('Authorization') });
    };

    setAccessToken('stale-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    const result = await api.get('data').json();

    expect(refreshCalls).toBe(0);
    expect(result).toEqual({ auth: 'Bearer already-fresh' });
  });

  it('clears token and emits local logout event when refresh returns 401', async () => {
    const events: string[] = [];
    const unsubscribe = onAuthEvent((event) => events.push(event));
    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        return jsonResponse({ code: 'AUTH_INVALID_SESSION', message: 'invalid session' }, 401);
      }
      return jsonResponse({ code: 'AUTH_INVALID_TOKEN', message: 'expired' }, 401);
    };

    setAccessToken('revoked-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    await expect(api.get('auth/me').json()).rejects.toSatisfy(
      (error: unknown) => isApiError(error) && error.status === 401,
    );

    unsubscribe();
    expect(getAccessToken()).toBeNull();
    expect(events).toEqual(['logout']);
  });

  it('does not attempt refresh on 401 from auth/login', async () => {
    const refreshSpy = vi.fn();
    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        refreshSpy();
        return jsonResponse({ access_token: 'unexpected' });
      }
      return jsonResponse(
        { code: 'AUTH_INVALID_CREDENTIALS', message: 'invalid username or password' },
        401,
      );
    };

    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    await expect(
      api.post('auth/login', { json: { username: 'alice', password: 'wrong' } }).json(),
    ).rejects.toSatisfy(
      (error: unknown) => isApiError(error) && error.code === 'AUTH_INVALID_CREDENTIALS',
    );
    expect(refreshSpy).not.toHaveBeenCalled();
  });

  it('propagates 500 from refresh without emitting logout', async () => {
    const events: string[] = [];
    const unsubscribe = onAuthEvent((event) => events.push(event));
    const mockFetch: typeof fetch = async (input) => {
      const request = input instanceof Request ? input : new Request(input);
      const { pathname } = new URL(request.url);

      if (pathname === '/api/auth/refresh') {
        return jsonResponse({ code: 'INTERNAL_ERROR', message: 'Internal Server Error' }, 500);
      }
      return jsonResponse({ code: 'AUTH_INVALID_TOKEN', message: 'expired' }, 401);
    };

    setAccessToken('valid-session-token');
    const { api } = createApiClient({ prefix: 'http://localhost/api', fetch: mockFetch });

    await expect(api.get('auth/me').json()).rejects.toSatisfy(
      (error: unknown) => isApiError(error) && error.status === 500,
    );

    unsubscribe();
    expect(getAccessToken()).toBe('valid-session-token');
    expect(events).toEqual([]);
  });
});
