import type {
  NotificationCategory,
  NotificationChannelKind,
  NotificationDeliveryStatus,
  NotificationSeverity,
} from '@solomast/api-client';

import type { SemanticTone } from '../../../shared/components/ui/badge';
import { cn } from '../../../shared/lib/cn';

/** Consistent 36px form input styling aligned with `PopoverSelect fullWidth`. */
export const NOTIFY_INPUT_CLS =
  'h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] transition-colors hover:border-[var(--sm-border-hover)] focus:border-[var(--sm-focus-ring)] focus:outline-none';

export const CATEGORY_META: Record<NotificationCategory, { label: string; tone: SemanticTone }> = {
  feedback: { label: '用户反馈', tone: 'accent' },
  git: { label: '代码仓库', tone: 'neutral' },
  project: { label: '项目协作', tone: 'ok' },
  system: { label: '系统事件', tone: 'warn' },
  security: { label: '安全审计', tone: 'error' },
};

export const SEVERITY_META: Record<NotificationSeverity, { label: string; tone: SemanticTone }> = {
  info: { label: '通知', tone: 'neutral' },
  warn: { label: '预警', tone: 'warn' },
  critical: { label: '严重', tone: 'error' },
};

export const CHANNEL_KIND_META: Record<
  NotificationChannelKind,
  { label: string; shortLabel: string; description: string }
> = {
  feishu: {
    label: '飞书机器人',
    shortLabel: '飞书',
    description: '支持飞书群自定义机器人 Webhook 与 HMAC 签名校验',
  },
  webhook: {
    label: '通用 Webhook',
    shortLabel: 'Webhook',
    description: '标准 JSON POST 推送，支持 HMAC-SHA256 请求头签名',
  },
  email_resend: {
    label: 'Resend 邮件',
    shortLabel: 'Resend',
    description: '通过 Resend API 发送高送达率告警与摘要邮件',
  },
  email_smtp: {
    label: 'SMTP 邮件',
    shortLabel: 'SMTP',
    description: '直连自建或企业邮箱 SMTP 服务器（支持 TLS / STARTTLS）',
  },
};

export const DELIVERY_STATUS_META: Record<
  NotificationDeliveryStatus,
  { label: string; tone: SemanticTone }
> = {
  queued: { label: '队列中', tone: 'accent' },
  succeeded: { label: '已送达', tone: 'ok' },
  failed: { label: '投递失败', tone: 'error' },
};

export const EVENT_CATEGORY_OPTIONS: readonly { value: NotificationCategory; label: string }[] = [
  { value: 'feedback', label: '用户反馈' },
  { value: 'git', label: '代码仓库' },
  { value: 'project', label: '项目协作' },
  { value: 'system', label: '系统事件' },
  { value: 'security', label: '安全审计' },
];

export interface NotifySwitchProps {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  description?: string;
  compact?: boolean;
  disabled?: boolean;
}

/** Custom accessible switch control replacing native browser checkboxes across themes. */
export function NotifySwitch({
  checked,
  onChange,
  label,
  description,
  compact = false,
  disabled = false,
}: NotifySwitchProps) {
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
        aria-label={label}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className="inline-flex min-h-[28px] cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] px-1 text-[12px] font-medium text-[var(--sm-text)] transition-colors hover:bg-[var(--sm-bg-hover)] disabled:cursor-not-allowed disabled:opacity-50"
      >
        {track}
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
      className="flex w-full cursor-pointer items-center justify-between gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3.5 py-2.5 text-left transition-colors hover:border-[var(--sm-border-hover)] disabled:cursor-not-allowed disabled:opacity-50"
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

/** Formats an ISO timestamp into a concise Chinese relative timestamp. */
export function formatNotifyTime(iso?: string | null): string {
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
