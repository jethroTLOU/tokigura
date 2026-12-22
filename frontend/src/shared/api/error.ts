import { type HTTPError, isHTTPError, isNetworkError, isTimeoutError } from 'ky';
import { z } from 'zod';

const ApiErrorResponseSchema = z.object({
  code: z.string(),
  message: z.string(),
  details: z.record(z.string(), z.unknown()).optional(),
  request_id: z.string().optional(),
});

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: Record<string, unknown>;
  readonly requestId?: string;
  readonly isNetworkError: boolean;

  constructor(params: {
    status: number;
    code: string;
    message: string;
    details?: Record<string, unknown>;
    requestId?: string;
    isNetworkError?: boolean;
    cause?: unknown;
  }) {
    super(params.message, params.cause !== undefined ? { cause: params.cause } : undefined);
    this.name = 'ApiError';
    this.status = params.status;
    this.code = params.code;
    this.details = params.details;
    this.requestId = params.requestId;
    this.isNetworkError = params.isNetworkError ?? false;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}

export async function parseHttpError(error: HTTPError): Promise<ApiError> {
  const { status } = error.response;
  let data: unknown = error.data;

  if (data === undefined && !error.response.bodyUsed) {
    try {
      data = await error.response.clone().json();
    } catch {
      data = undefined;
    }
  }

  const parsed = ApiErrorResponseSchema.safeParse(data);
  if (parsed.success) {
    return new ApiError({
      status,
      code: parsed.data.code,
      message: parsed.data.message,
      details: parsed.data.details,
      requestId: parsed.data.request_id,
      cause: error,
    });
  }

  return new ApiError({
    status,
    code: `HTTP_${status}`,
    message: error.message || `Request failed with status ${status}`,
    cause: error,
  });
}

export function normalizeApiError(error: unknown): ApiError {
  if (isApiError(error)) {
    return error;
  }

  if (isTimeoutError(error)) {
    return new ApiError({
      status: 0,
      code: 'TIMEOUT_ERROR',
      message: error.message || 'Request timed out',
      isNetworkError: true,
      cause: error,
    });
  }

  if (isNetworkError(error)) {
    return new ApiError({
      status: 0,
      code: 'NETWORK_ERROR',
      message: error.message || 'Network error',
      isNetworkError: true,
      cause: error,
    });
  }

  if (isHTTPError(error)) {
    const { status } = error.response;
    const parsed = ApiErrorResponseSchema.safeParse(error.data);
    if (parsed.success) {
      return new ApiError({
        status,
        code: parsed.data.code,
        message: parsed.data.message,
        details: parsed.data.details,
        requestId: parsed.data.request_id,
        cause: error,
      });
    }

    return new ApiError({
      status,
      code: `HTTP_${status}`,
      message: error.message || `Request failed with status ${status}`,
      cause: error,
    });
  }

  if (error instanceof TypeError) {
    return new ApiError({
      status: 0,
      code: 'NETWORK_ERROR',
      message: error.message || 'Network error',
      isNetworkError: true,
      cause: error,
    });
  }

  return new ApiError({
    status: 0,
    code: 'UNKNOWN_ERROR',
    message: error instanceof Error ? error.message : 'Unknown error',
    cause: error,
  });
}
