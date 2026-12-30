import type { ErrorResponse } from './generated/types.gen';

/**
 * Normalized API failure thrown by SoloMast client interceptors for HTTP non-2xx
 * responses and network transport errors so TanStack Query sees real Error instances.
 */
export class ApiClientError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId: string;
  readonly details: Record<string, unknown>;
  readonly isNetworkError: boolean;

  constructor(params: {
    status: number;
    code: string;
    message: string;
    requestId?: string;
    details?: Record<string, unknown>;
    isNetworkError?: boolean;
    cause?: unknown;
  }) {
    super(params.message, { cause: params.cause });
    this.name = 'ApiClientError';
    this.status = params.status;
    this.code = params.code;
    this.requestId = params.requestId ?? '';
    this.details = params.details ?? {};
    this.isNetworkError = params.isNetworkError ?? false;
  }
}

/** Type guard checking whether an unknown thrown value is an ApiClientError. */
export function isApiClientError(err: unknown): err is ApiClientError {
  return err instanceof ApiClientError;
}

/** Returns true when err represents an HTTP 401 Unauthenticated failure. */
export function isUnauthorizedError(err: unknown): boolean {
  return isApiClientError(err) && err.status === 401;
}

/** Returns true when err represents an HTTP 403 Forbidden failure. */
export function isForbiddenError(err: unknown): boolean {
  return isApiClientError(err) && err.status === 403;
}

/** Returns true when err represents an HTTP 409 Conflict failure. */
export function isConflictError(err: unknown): boolean {
  return isApiClientError(err) && err.status === 409;
}

/**
 * Determines whether TanStack Query should retry a failed request.
 * Never retries 4xx client errors or aborted requests; retries network/5xx briefly.
 */
export function shouldRetryApiError(failureCount: number, err: unknown): boolean {
  if (failureCount >= 1) return false;
  if (err instanceof DOMException && err.name === 'AbortError') return false;
  if (isApiClientError(err)) {
    if (err.status >= 400 && err.status < 500) return false;
    return err.isNetworkError || err.status >= 500;
  }
  return false;
}

/** Converts raw Hey API interceptor errors and HTTP responses into ApiClientError. */
export function toApiClientError(rawError: unknown, response?: Response): ApiClientError {
  if (rawError instanceof ApiClientError) {
    return rawError;
  }

  const status = response?.status ?? 0;
  if (isErrorResponsePayload(rawError)) {
    return new ApiClientError({
      status,
      code: rawError.code,
      message: rawError.message,
      requestId: rawError.requestId,
      details: rawError.details,
      cause: rawError,
    });
  }

  if (typeof rawError === 'string' && rawError.trim().length > 0) {
    return new ApiClientError({
      status,
      code: status > 0 ? `HTTP_${status}` : 'REQUEST_FAILED',
      message: rawError.trim(),
      cause: rawError,
    });
  }

  if (rawError instanceof Error) {
    return new ApiClientError({
      status,
      code: status > 0 ? `HTTP_${status}` : 'NETWORK_ERROR',
      message: rawError.message || 'Unable to reach SoloMast panel.',
      isNetworkError: status === 0,
      cause: rawError,
    });
  }

  return new ApiClientError({
    status,
    code: status > 0 ? `HTTP_${status}` : 'UNKNOWN_ERROR',
    message: status > 0 ? `Request failed with HTTP ${status}.` : 'Unable to reach SoloMast panel.',
    isNetworkError: status === 0,
    cause: rawError,
  });
}

const KNOWN_CODE_MESSAGES: Record<string, string> = {
  SETUP_ENTRY_REQUIRED: '请从安装终端显示的初始化链接进入，再创建管理员账号。',
  UNAUTHENTICATED: '登录状态已失效，请重新登录。',
  INVALID_CREDENTIALS: '用户名或密码错误，请核对后重试。',
  RATE_LIMITED: '操作过于频繁，请稍后再试。',
  ALREADY_BOOTSTRAPPED: '面板已完成初始化，请直接登录。',
  ADMIN_ENTRY_REQUIRED: '请先通过安全管理入口访问后再登录。',
  WORKSPACE_ACCESS_DENIED: '当前账号无权访问该工作区。',
  SECRET_IN_USE: '该密钥正被 AI 模型引用，请先解绑或更换模型密钥后再删除。',
  SECRET_NOT_FOUND: '未找到指定密钥，可能已被删除或无权访问。',
  MODEL_NOT_FOUND: '未找到指定模型配置。',
  MODEL_DISABLED: '当前所选模型已停用，请手动启用或切换其他模型。',
  MODEL_BUDGET_EXCEEDED:
    '当前模型已超出本月预算上限，系统不会自动切换付费通道，请手动调整预算或更换模型。',
  PROJECT_SLUG_CONFLICT: '该项目 Slug 在当前工作区已存在，请更换后重试。',
  IDEA_ALREADY_CONVERTED: '该想法已转为项目，无法修改状态。',
  TASK_NOT_CANCELABLE: '该任务已处于终态，无法取消。',
  NETWORK_ERROR: '无法连接到 SoloMast 面板服务，请确认后端已启动。',
};

/** Formats an unknown API failure into a concise operator-facing Chinese message. */
export function formatApiError(err: unknown, fallback = '请求失败，请稍后重试。'): string {
  if (isApiClientError(err)) {
    const mapped = KNOWN_CODE_MESSAGES[err.code];
    if (mapped) return mapped;
    return err.message || fallback;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}

function isErrorResponsePayload(value: unknown): value is ErrorResponse {
  if (typeof value !== 'object' || value === null) return false;
  const candidate = value as Partial<ErrorResponse>;
  return typeof candidate.code === 'string' && typeof candidate.message === 'string';
}
