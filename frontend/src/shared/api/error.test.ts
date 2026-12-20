import { HTTPError, NetworkError, type NormalizedOptions, TimeoutError } from 'ky';
import { describe, expect, it } from 'vitest';

import { api } from './client';
import { ApiError, isApiError, normalizeApiError, parseHttpError } from './error';

function createHttpError(response: Response, url = 'http://localhost/api/auth/me') {
  const request = new Request(url);
  return new HTTPError(response, request, {} as NormalizedOptions);
}

describe('parseHttpError', () => {
  it('parses structured backend error responses', async () => {
    const response = new Response(
      JSON.stringify({
        code: 'VALIDATION_FAILED',
        message: 'validation failed',
        details: { username: 'username is required' },
        request_id: 'req-123',
      }),
      {
        status: 422,
        headers: { 'Content-Type': 'application/json' },
      },
    );

    const parsed = await parseHttpError(createHttpError(response));

    expect(parsed).toBeInstanceOf(ApiError);
    expect(parsed.status).toBe(422);
    expect(parsed.code).toBe('VALIDATION_FAILED');
    expect(parsed.message).toBe('validation failed');
    expect(parsed.details).toEqual({ username: 'username is required' });
    expect(parsed.requestId).toBe('req-123');
    expect(parsed.isNetworkError).toBe(false);
  });

  it('falls back to HTTP status code when response body is not JSON', async () => {
    const response = new Response('Bad Gateway', {
      status: 502,
      headers: { 'Content-Type': 'text/plain' },
    });

    const parsed = await parseHttpError(createHttpError(response));

    expect(parsed.status).toBe(502);
    expect(parsed.code).toBe('HTTP_502');
    expect(parsed.isNetworkError).toBe(false);
  });
});

describe('normalizeApiError', () => {
  it('returns an existing ApiError instance unchanged', () => {
    const original = new ApiError({
      status: 401,
      code: 'AUTH_INVALID_CREDENTIALS',
      message: 'invalid username or password',
    });

    const normalized = normalizeApiError(original);

    expect(normalized).toBe(original);
    expect(isApiError(normalized)).toBe(true);
  });

  it('maps TimeoutError to TIMEOUT_ERROR network error', () => {
    const timeoutError = new TimeoutError(new Request('http://localhost/api/auth/me'));

    const normalized = normalizeApiError(timeoutError);

    expect(normalized.status).toBe(0);
    expect(normalized.code).toBe('TIMEOUT_ERROR');
    expect(normalized.isNetworkError).toBe(true);
  });

  it('maps NetworkError and TypeError to NETWORK_ERROR', () => {
    const networkError = new NetworkError(new Request('http://localhost/api/auth/me'));
    expect(normalizeApiError(networkError).code).toBe('NETWORK_ERROR');
    expect(normalizeApiError(networkError).isNetworkError).toBe(true);

    const typeError = new TypeError('Failed to fetch');
    expect(normalizeApiError(typeError).code).toBe('NETWORK_ERROR');
    expect(normalizeApiError(typeError).isNetworkError).toBe(true);
  });

  it('maps raw HTTPError fallback', () => {
    const httpError = createHttpError(new Response('oops', { status: 500 }));
    const normalized = normalizeApiError(httpError);

    expect(normalized.status).toBe(500);
    expect(normalized.code).toBe('HTTP_500');
    expect(normalized.isNetworkError).toBe(false);
  });

  it('wraps unknown errors', () => {
    const normalizedError = normalizeApiError(new Error('Boom'));
    expect(normalizedError.status).toBe(0);
    expect(normalizedError.code).toBe('UNKNOWN_ERROR');
    expect(normalizedError.message).toBe('Boom');
    expect(normalizedError.isNetworkError).toBe(false);

    const normalizedString = normalizeApiError('unexpected');
    expect(normalizedString.code).toBe('UNKNOWN_ERROR');
    expect(normalizedString.message).toBe('Unknown error');
    expect(isApiError('unexpected')).toBe(false);
  });
});

describe('api client beforeError hook', () => {
  it('rejects with structured ApiError on backend error responses', async () => {
    const mockClient = api.extend({
      prefix: 'http://localhost/api',
      fetch: async () =>
        new Response(
          JSON.stringify({
            code: 'AUTH_INVALID_CREDENTIALS',
            message: 'invalid username or password',
            details: { field: 'password' },
            request_id: 'req-456',
          }),
          {
            status: 401,
            headers: { 'Content-Type': 'application/json' },
          },
        ),
    });

    await expect(
      mockClient.post('auth/login', { json: { username: 'a', password: 'b' } }),
    ).rejects.toSatisfy(
      (error: unknown) =>
        isApiError(error) &&
        error.status === 401 &&
        error.code === 'AUTH_INVALID_CREDENTIALS' &&
        error.message === 'invalid username or password' &&
        error.requestId === 'req-456',
    );
  });
});
