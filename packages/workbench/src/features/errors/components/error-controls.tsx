import type { ErrorIssueStatus, ErrorLevel, ErrorPlatform } from '@solomast/api-client';

import type { SemanticTone } from '../../../shared/components/ui/badge';
import { cn } from '../../../shared/lib/cn';

/** Consistent 36px form input styling matching `PopoverSelect fullWidth`. */
export const ERROR_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export const ERROR_TEXTAREA_CLS =
  'w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.55] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export const ISSUE_STATUS_META: Record<ErrorIssueStatus, { label: string; tone: SemanticTone }> = {
  open: { label: '待处理', tone: 'error' },
  regressed: { label: '再次出现', tone: 'error' },
  in_progress: { label: '处理中', tone: 'accent' },
  resolved: { label: '已修复', tone: 'ok' },
  ignored: { label: '已忽略', tone: 'neutral' },
};

export const ERROR_LEVEL_META: Record<ErrorLevel, { label: string; tone: SemanticTone }> = {
  fatal: { label: '致命', tone: 'error' },
  error: { label: '错误', tone: 'warn' },
  warning: { label: '告警', tone: 'neutral' },
};

export const ERROR_PLATFORM_LABELS: Record<ErrorPlatform, string> = {
  web: 'Web 前端',
  backend: '后端服务',
  electron: 'Electron',
  android: 'Android',
  ios: 'iOS',
  go: 'Go 程序',
  cli: 'CLI 工具',
  updater: '应用更新',
  other: '其他',
};

export interface ErrorSwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  description?: string;
  compact?: boolean;
  disabled?: boolean;
}

/** Custom accessible switch control replacing native browser checkboxes across themes. */
export function ErrorSwitch({
  checked,
  onChange,
  label,
  description,
  compact = false,
  disabled = false,
}: ErrorSwitchProps) {
  const track = (
    <span
      aria-hidden="true"
      className={cn(
        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors',
        checked
          ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-fg)]'
          : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)]',
      )}
    >
      <span
        className={cn(
          'inline-block size-3.5 rounded-full bg-white shadow-sm transition-transform',
          checked ? 'translate-x-[18px]' : 'translate-x-[2px]',
        )}
      />
    </span>
  );

  if (compact) {
    return (
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className="inline-flex min-h-[30px] cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] px-1.5 text-[12px] font-medium text-[var(--sm-text-muted)] transition-colors hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)] disabled:opacity-50"
      >
        {track}
        <span>{label}</span>
      </button>
    );
  }

  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-left transition-colors hover:border-[var(--sm-border-hover)] disabled:opacity-50"
    >
      <div className="min-w-0">
        <div className="text-[13px] font-medium text-[var(--sm-text)]">{label}</div>
        {description ? (
          <div className="mt-0.5 text-[11.5px] leading-[1.45] text-[var(--sm-text-muted)]">
            {description}
          </div>
        ) : null}
      </div>
      {track}
    </button>
  );
}

/** Formats an ISO timestamp into a concise Chinese relative label. */
export function formatErrorTime(iso?: string | null): string {
  if (!iso) return '—';
  const ts = Date.parse(iso);
  if (Number.isNaN(ts)) return iso;
  const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
  if (diffSec < 60) return '刚刚';
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
  if (diffSec < 86400 * 7) return `${Math.floor(diffSec / 86400)} 天前`;
  return new Date(ts).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' });
}

export type SnippetStack = 'js' | 'go' | 'python' | 'curl';

/** Builds copy-ready minimal reporting snippets tailored to the active panel origin and ingest key. */
export function buildIngestSnippet(stack: SnippetStack, origin: string, key: string): string {
  const endpoint = `${origin.replace(/\/+$/, '')}/api/v1/ingest/errors`;
  const shownKey = key || '<YOUR_PROJECT_ERROR_KEY>';

  if (stack === 'js') {
    return `window.addEventListener('error', (event) => {
  fetch('${endpoint}', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-SoloMast-Error-Key': '${shownKey}' },
    body: JSON.stringify({
      exceptionType: event.error?.name || 'Error',
      message: event.message,
      stackTrace: event.error?.stack || '',
      platform: 'web',
      environment: 'production',
      releaseVersion: 'v1.0.0',
    }),
  }).catch(() => {});
});`;
  }

  if (stack === 'go') {
    return `payload := map[string]any{
  "exceptionType": "panic",
  "message": fmt.Sprint(recovered),
  "stackTrace": string(debug.Stack()),
  "level": "fatal",
  "platform": "go",
  "environment": "production",
  "releaseVersion": "v1.0.0",
}
// POST ${endpoint} with Header "X-SoloMast-Error-Key: ${shownKey}"`;
  }

  if (stack === 'python') {
    return `import traceback, urllib.request, json

def report_error(exc: Exception):
    body = json.dumps({
        "exceptionType": type(exc).__name__,
        "message": str(exc),
        "stackTrace": traceback.format_exc(),
        "platform": "backend",
        "environment": "production",
        "releaseVersion": "v1.0.0",
    }).encode()
    req = urllib.request.Request(
        "${endpoint}", data=body,
        headers={"Content-Type": "application/json", "X-SoloMast-Error-Key": "${shownKey}"},
    )
    urllib.request.urlopen(req, timeout=3)`;
  }

  return `curl -X POST '${endpoint}' \\
  -H 'Content-Type: application/json' \\
  -H 'X-SoloMast-Error-Key: ${shownKey}' \\
  -d '{
    "exceptionType": "TypeError",
    "message": "Cannot read properties of undefined",
    "stackTrace": "TypeError: ...\\n    at render (src/app.tsx:42:11)",
    "level": "error",
    "platform": "web",
    "environment": "production",
    "releaseVersion": "v1.0.0"
  }'`;
}
