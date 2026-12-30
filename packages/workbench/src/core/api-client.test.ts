import {
  ApiClientError,
  formatApiError,
  isUnauthorizedError,
  shouldRetryApiError,
  toApiClientError,
} from '@solomast/api-client';
import { describe, expect, it } from 'vitest';

describe('SoloMast API error normalization and retry policy', () => {
  it('normalizes structured backend ErrorResponse into ApiClientError', () => {
    const response = new Response(null, { status: 409 });
    const err = toApiClientError(
      {
        code: 'MODEL_BUDGET_EXCEEDED',
        message: 'Budget limit reached',
        requestId: 'req_123',
      },
      response,
    );

    expect(err).toBeInstanceOf(ApiClientError);
    expect(err).toBeInstanceOf(Error);
    expect(err.status).toBe(409);
    expect(err.code).toBe('MODEL_BUDGET_EXCEEDED');
    expect(err.requestId).toBe('req_123');
    expect(formatApiError(err)).toContain('本月预算上限');
  });

  it('never retries 4xx client errors or AbortError, and retries 5xx/network once', () => {
    const err401 = new ApiClientError({ status: 401, code: 'UNAUTHENTICATED', message: 'nope' });
    const err409 = new ApiClientError({ status: 409, code: 'SECRET_IN_USE', message: 'in use' });
    const err503 = new ApiClientError({ status: 503, code: 'UNAVAILABLE', message: 'down' });
    const netErr = new ApiClientError({
      status: 0,
      code: 'NETWORK_ERROR',
      message: 'offline',
      isNetworkError: true,
    });

    expect(isUnauthorizedError(err401)).toBe(true);
    expect(shouldRetryApiError(0, err401)).toBe(false);
    expect(shouldRetryApiError(0, err409)).toBe(false);
    expect(shouldRetryApiError(0, new DOMException('Aborted', 'AbortError'))).toBe(false);
    expect(shouldRetryApiError(0, err503)).toBe(true);
    expect(shouldRetryApiError(1, err503)).toBe(false);
    expect(shouldRetryApiError(0, netErr)).toBe(true);
  });
});
