import type {
  CreateNotificationChannelRequest,
  NotificationCategory,
  NotificationChannel,
  NotificationChannelConfigInput,
  NotificationChannelKind,
  NotificationSeverity,
  UpdateNotificationChannelRequest,
} from '@solomast/api-client';
import { useState } from 'react';

import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { cn } from '../../../../../shared/lib/cn';
import {
  CHANNEL_KIND_META,
  EVENT_CATEGORY_OPTIONS,
  NOTIFY_INPUT_CLS,
  NotifySwitch,
} from '../../../components/notify-controls';
import { ChannelTransportFields, type TransportFieldsState } from './channel-transport-fields';

export interface ChannelDialogProps {
  open: boolean;
  editing: NotificationChannel | null;
  pending: boolean;
  errorText: string;
  onClose: () => void;
  onCreate: (body: CreateNotificationChannelRequest) => void;
  onUpdate: (channelId: string, body: UpdateNotificationChannelRequest) => void;
}

const KIND_OPTIONS = (Object.keys(CHANNEL_KIND_META) as NotificationChannelKind[]).map((k) => ({
  id: k,
  label: CHANNEL_KIND_META[k].label,
}));

const SEVERITY_OPTIONS: readonly { id: NotificationSeverity; label: string }[] = [
  { id: 'info', label: '全部级别（通知及以上）' },
  { id: 'warn', label: '预警及以上' },
  { id: 'critical', label: '仅严重告警' },
];

const INITIAL_TRANSPORT: TransportFieldsState = {
  webhookUrl: '',
  signingSecret: '',
  apiKey: '',
  fromEmail: '',
  toEmailsText: '',
  smtpHost: '',
  smtpPort: '587',
  smtpUsername: '',
  smtpPassword: '',
  smtpUseTls: true,
};

function buildConfigInput(
  kind: NotificationChannelKind,
  state: TransportFieldsState,
): NotificationChannelConfigInput | undefined {
  if (kind === 'feishu' || kind === 'webhook') {
    const cfg: NotificationChannelConfigInput = {};
    if (state.webhookUrl.trim()) cfg.webhookUrl = state.webhookUrl.trim();
    if (state.signingSecret.trim()) cfg.signingSecret = state.signingSecret.trim();
    return Object.keys(cfg).length > 0 ? cfg : undefined;
  }
  const toEmails = state.toEmailsText
    .split(/[,;\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
  if (kind === 'email_resend') {
    const cfg: NotificationChannelConfigInput = {};
    if (state.apiKey.trim()) cfg.apiKey = state.apiKey.trim();
    if (state.fromEmail.trim()) cfg.fromEmail = state.fromEmail.trim();
    if (toEmails.length > 0) cfg.toEmails = toEmails;
    return Object.keys(cfg).length > 0 ? cfg : undefined;
  }
  const portNum = Number.parseInt(state.smtpPort, 10);
  const cfg: NotificationChannelConfigInput = {};
  if (state.smtpHost.trim()) cfg.smtpHost = state.smtpHost.trim();
  if (!Number.isNaN(portNum) && portNum > 0) cfg.smtpPort = portNum;
  if (state.smtpUsername.trim()) cfg.smtpUsername = state.smtpUsername.trim();
  if (state.smtpPassword) cfg.smtpPassword = state.smtpPassword;
  if (state.fromEmail.trim()) cfg.fromEmail = state.fromEmail.trim();
  if (toEmails.length > 0) cfg.toEmails = toEmails;
  if (Object.keys(cfg).length > 0) cfg.smtpUseTls = state.smtpUseTls;
  return Object.keys(cfg).length > 0 ? cfg : undefined;
}

/** Create or edit modal for workspace external notification channels. */
export function ChannelDialog({
  open,
  editing,
  pending,
  errorText,
  onClose,
  onCreate,
  onUpdate,
}: ChannelDialogProps) {
  const [name, setName] = useState(editing?.name ?? '');
  const [kind, setKind] = useState<NotificationChannelKind>(editing?.kind ?? 'feishu');
  const [enabled, setEnabled] = useState(editing?.enabled ?? true);
  const [minSeverity, setMinSeverity] = useState<NotificationSeverity>(
    editing?.minSeverity ?? 'info',
  );
  const [events, setEvents] = useState<string[]>(editing?.events ?? []);
  const [transport, setTransport] = useState<TransportFieldsState>(INITIAL_TRANSPORT);

  const toggleEvent = (cat: NotificationCategory) => {
    setEvents((prev) =>
      prev.includes(cat) ? prev.filter((item) => item !== cat) : [...prev, cat],
    );
  };

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const config = buildConfigInput(kind, transport);
    if (editing) {
      onUpdate(editing.id, {
        name: name.trim(),
        enabled,
        events,
        minSeverity,
        ...(config ? { config } : {}),
      });
      return;
    }
    onCreate({ name: name.trim(), kind, enabled, events, minSeverity, config: config ?? {} });
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={editing ? `编辑渠道 · ${editing.name}` : '新增外部通知渠道'}
      subtitle="渠道密钥由服务端信封加密保存，仅用于后台安全投递，接口永不回显明文。"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={pending}>
            取消
          </Button>
          <Button type="submit" form="notify-channel-form" disabled={pending || !name.trim()}>
            {pending ? '保存中…' : editing ? '保存修改' : '创建渠道'}
          </Button>
        </>
      }
    >
      <form id="notify-channel-form" onSubmit={handleSubmit} className="space-y-4">
        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <div className="space-y-1.5">
            <label
              htmlFor="nch-name"
              className="block text-[12px] font-medium text-[var(--sm-text)]"
            >
              渠道名称
            </label>
            <input
              id="nch-name"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如 飞书研发值班群"
              className={NOTIFY_INPUT_CLS}
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">渠道类型</span>
            <PopoverSelect
              ariaLabel="选择渠道类型"
              fullWidth
              value={kind}
              options={KIND_OPTIONS}
              onChange={(next) => {
                if (!editing) setKind(next as NotificationChannelKind);
              }}
            />
          </div>
        </div>

        <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">
              最低触发级别
            </span>
            <PopoverSelect
              ariaLabel="选择最低触发级别"
              fullWidth
              value={minSeverity}
              options={SEVERITY_OPTIONS}
              onChange={(next) => setMinSeverity(next as NotificationSeverity)}
            />
          </div>
          <div className="space-y-1.5">
            <span className="block text-[12px] font-medium text-[var(--sm-text)]">订阅分类</span>
            <div className="flex min-h-[36px] flex-wrap items-center gap-1.5">
              {EVENT_CATEGORY_OPTIONS.map((opt) => {
                const active = events.includes(opt.value);
                return (
                  <button
                    key={opt.value}
                    type="button"
                    onClick={() => toggleEvent(opt.value)}
                    className={cn(
                      'cursor-pointer rounded-full border px-2.5 py-1 text-[11.5px] font-medium transition-colors',
                      active
                        ? 'border-[var(--sm-tint-indigo-border)] bg-[var(--sm-tint-indigo-bg)] text-[var(--sm-tint-indigo-fg)]'
                        : 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    {opt.label}
                  </button>
                );
              })}
            </div>
            <p className="text-[11px] text-[var(--sm-text-muted)]">
              {events.length === 0 ? '未勾选时默认订阅全部事件分类。' : '仅推送已选分类的事件。'}
            </p>
          </div>
        </div>

        <ChannelTransportFields
          kind={kind}
          editing={editing}
          state={transport}
          onChange={(patch) => setTransport((prev) => ({ ...prev, ...patch }))}
        />

        <NotifySwitch
          checked={enabled}
          onChange={setEnabled}
          label="启用此通知渠道"
          description="停用后将暂停后台异步投递，但仍可手动执行连通性测试。"
        />

        {errorText ? (
          <p className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-coral-border)] bg-[var(--sm-tint-coral-bg)] px-3 py-2 text-[12px] text-[var(--sm-tint-coral-fg)]">
            {errorText}
          </p>
        ) : null}
      </form>
    </Modal>
  );
}
