import {
  createGitWebhook,
  type GitWebhook,
  type GitWebhookEvent,
  updateGitWebhook,
} from '@solomast/api-client';
import { useState } from 'react';
import { useRepoAction } from '../../api/management';
import { ActionModal, Field, Toggle } from '../../components/action';
import { httpsUrl, SecretPicker } from '../../components/remote';
import { useMemberRepo } from '../../components/repository';

export function Editor({ hook, close }: { hook?: GitWebhook; close: () => void }) {
  const { scope, client } = useMemberRepo();
  // Redacted query parameters cannot be reconstructed. Only send a replacement URL on explicit input.
  const [url, setUrl] = useState('');
  const [events, setEvents] = useState<GitWebhookEvent[]>(hook?.events ?? ['push']);
  const [active, setActive] = useState(hook?.active ?? true);
  const [secret, setSecret] = useState(hook?.secretId ?? '');
  const valid = (!!hook && !url.trim()) || httpsUrl.safeParse(url.trim()).success;
  const save = useRepoAction(
    scope,
    () => {
      const body = {
        events,
        active,
        secretId: secret === (hook?.secretId ?? '') ? undefined : secret,
      };
      return hook
        ? updateGitWebhook({
            client,
            path: { ...scope, webhookId: hook.id },
            body: { ...body, targetUrl: url.trim() || undefined },
          })
        : createGitWebhook({ client, path: scope, body: { ...body, targetUrl: url.trim() } });
    },
    close,
  );
  return (
    <ActionModal
      title={hook ? '编辑 Webhook' : '新建 Webhook'}
      close={close}
      action={save}
      disabled={!valid || !events.length}
      submit="保存订阅"
    >
      {hook && (
        <p className="repo-sub break-all">
          当前地址 {hook.targetUrl}（已隐藏查询参数）。留空保留原地址。
        </p>
      )}
      <Field
        label="目标 URL"
        value={url}
        set={setUrl}
        hint="https://…"
        error={url && !valid ? '请填写不含账号密码的 HTTPS 地址' : undefined}
      />
      <div className="repo-bar">
        {(['push', 'pull_request', 'release'] as const).map((event) => (
          <Toggle
            key={event}
            checked={events.includes(event)}
            set={(checked) =>
              setEvents(checked ? [...events, event] : events.filter((e) => e !== event))
            }
          >
            {event}
          </Toggle>
        ))}
      </div>
      {!events.length && <p className="repo-error">请至少选择一个事件</p>}
      <SecretPicker value={secret} set={setSecret} signing />
      <Toggle checked={active} set={setActive}>
        启用订阅
      </Toggle>
    </ActionModal>
  );
}
