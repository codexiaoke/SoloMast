import type { NotificationChannel, NotificationChannelKind } from '@solomast/api-client';

import { NOTIFY_INPUT_CLS, NotifySwitch } from '../../../components/notify-controls';

export interface TransportFieldsState {
  webhookUrl: string;
  signingSecret: string;
  apiKey: string;
  fromEmail: string;
  toEmailsText: string;
  smtpHost: string;
  smtpPort: string;
  smtpUsername: string;
  smtpPassword: string;
  smtpUseTls: boolean;
}

export interface ChannelTransportFieldsProps {
  kind: NotificationChannelKind;
  editing: NotificationChannel | null;
  state: TransportFieldsState;
  onChange: (patch: Partial<TransportFieldsState>) => void;
}

/** Transport-specific credential and endpoint fields rendered inside ChannelDialog. */
export function ChannelTransportFields({
  kind,
  editing,
  state,
  onChange,
}: ChannelTransportFieldsProps) {
  const isEmail = kind === 'email_resend' || kind === 'email_smtp';
  const secretHint = editing ? '留空则保留已加密凭据' : '可选，填写后自动附带 HMAC-SHA256 签名';

  if (!isEmail) {
    return (
      <div className="space-y-3.5 border-t border-[var(--sm-hairline)] pt-3.5">
        <div className="space-y-1.5">
          <label htmlFor="nch-url" className="block text-[12px] font-medium text-[var(--sm-text)]">
            Webhook 地址 (HTTPS)
          </label>
          <input
            id="nch-url"
            type="url"
            required={!editing}
            value={state.webhookUrl}
            onChange={(e) => onChange({ webhookUrl: e.target.value })}
            placeholder={
              editing
                ? `当前目标：${editing.targetSummary}（留空保持不变）`
                : kind === 'feishu'
                  ? 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
                  : 'https://hooks.example.com/solomast'
            }
            className={NOTIFY_INPUT_CLS}
          />
        </div>
        <div className="space-y-1.5">
          <label
            htmlFor="nch-secret"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            签名密钥
          </label>
          <input
            id="nch-secret"
            type="password"
            value={state.signingSecret}
            onChange={(e) => onChange({ signingSecret: e.target.value })}
            placeholder={secretHint}
            className={NOTIFY_INPUT_CLS}
          />
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-3.5 border-t border-[var(--sm-hairline)] pt-3.5">
      {kind === 'email_resend' ? (
        <div className="space-y-1.5">
          <label
            htmlFor="nch-apikey"
            className="block text-[12px] font-medium text-[var(--sm-text)]"
          >
            Resend API Key
          </label>
          <input
            id="nch-apikey"
            type="password"
            required={!editing}
            value={state.apiKey}
            onChange={(e) => onChange({ apiKey: e.target.value })}
            placeholder={editing ? '留空则保留已加密 API Key' : 're_...'}
            className={NOTIFY_INPUT_CLS}
          />
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-3">
            <div className="space-y-1.5 sm:col-span-2">
              <label
                htmlFor="nch-host"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                SMTP 主机
              </label>
              <input
                id="nch-host"
                required={!editing}
                value={state.smtpHost}
                onChange={(e) => onChange({ smtpHost: e.target.value })}
                placeholder="smtp.example.com"
                className={NOTIFY_INPUT_CLS}
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="nch-port"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                端口
              </label>
              <input
                id="nch-port"
                type="number"
                value={state.smtpPort}
                onChange={(e) => onChange({ smtpPort: e.target.value })}
                className={NOTIFY_INPUT_CLS}
              />
            </div>
          </div>
          <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
            <div className="space-y-1.5">
              <label
                htmlFor="nch-user"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                SMTP 账号
              </label>
              <input
                id="nch-user"
                value={state.smtpUsername}
                onChange={(e) => onChange({ smtpUsername: e.target.value })}
                placeholder="可选"
                className={NOTIFY_INPUT_CLS}
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="nch-pass"
                className="block text-[12px] font-medium text-[var(--sm-text)]"
              >
                SMTP 密码
              </label>
              <input
                id="nch-pass"
                type="password"
                value={state.smtpPassword}
                onChange={(e) => onChange({ smtpPassword: e.target.value })}
                placeholder={editing ? '留空保持不变' : '可选'}
                className={NOTIFY_INPUT_CLS}
              />
            </div>
          </div>
          <NotifySwitch
            checked={state.smtpUseTls}
            onChange={(next) => onChange({ smtpUseTls: next })}
            label="启用 TLS / STARTTLS 加密传输"
          />
        </>
      )}

      <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
        <div className="space-y-1.5">
          <label htmlFor="nch-from" className="block text-[12px] font-medium text-[var(--sm-text)]">
            发件人邮箱
          </label>
          <input
            id="nch-from"
            type="email"
            required={!editing}
            value={state.fromEmail}
            onChange={(e) => onChange({ fromEmail: e.target.value })}
            placeholder="alerts@example.com"
            className={NOTIFY_INPUT_CLS}
          />
        </div>
        <div className="space-y-1.5">
          <label htmlFor="nch-to" className="block text-[12px] font-medium text-[var(--sm-text)]">
            收件人邮箱（逗号分隔）
          </label>
          <input
            id="nch-to"
            required={!editing}
            value={state.toEmailsText}
            onChange={(e) => onChange({ toEmailsText: e.target.value })}
            placeholder="ops@example.com, owner@example.com"
            className={NOTIFY_INPUT_CLS}
          />
        </div>
      </div>
    </div>
  );
}
