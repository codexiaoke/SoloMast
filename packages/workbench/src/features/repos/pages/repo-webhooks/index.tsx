import {
  deleteGitWebhook,
  type GitWebhook,
  listGitWebhooks,
  pingGitWebhook,
  updateGitWebhook,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { Confirm, Failure, Toggle } from '../../components/action';
import { Pending } from '../../components/common';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { Deliveries } from './deliveries';
import { Editor } from './editor';

export function RepoWebhooksPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props} adminOnly>
      <Subscriptions />
    </WorkspaceRepo>
  );
}
function Subscriptions() {
  const { reader, client, scope: path } = useMemberRepo();
  const [open, setOpen] = useState(false);
  const list = useQuery({
    queryKey: [...reader.key, 'webhooks'],
    queryFn: ({ signal }) => listGitWebhooks({ client, path, signal }),
  });
  return (
    <>
      <div className="repo-bar justify-between">
        <h1 className="repo-heading">Webhook 订阅</h1>
        <Button onClick={() => setOpen(true)}>新建 Webhook</Button>
      </div>
      {!list.data || list.error ? (
        <Pending error={list.error} />
      ) : list.data.items.length ? (
        list.data.items.map((h) => <Subscription key={h.id} hook={h} />)
      ) : (
        <p className="repo-card">暂无订阅</p>
      )}
      {open && <Editor close={() => setOpen(false)} />}
    </>
  );
}
function Subscription({ hook }: { hook: GitWebhook }) {
  const { client, scope } = useMemberRepo();
  const path = { ...scope, webhookId: hook.id };
  const [edit, setEdit] = useState(false);
  const [show, setShow] = useState(false);
  const ping = useRepoAction(
    scope,
    () => pingGitWebhook({ client, path }),
    () => setShow(true),
  );
  const toggle = useRepoAction(scope, (active: boolean) =>
    updateGitWebhook({ client, path, body: { active } }),
  );
  return (
    <article className="repo-card repo-stack">
      <div className="repo-bar">
        <h2 className="sm-mono">{hook.targetUrl}</h2>
        <Badge tone={hook.active ? 'ok' : 'neutral'}>{hook.active ? '启用中' : '已停用'}</Badge>
        <fieldset disabled={toggle.isPending} className="ml-auto">
          <Toggle checked={hook.active} set={toggle.mutate}>
            启用订阅
          </Toggle>
        </fieldset>
      </div>
      <div className="repo-bar">
        {hook.events.map((event) => (
          <Badge key={event}>{event}</Badge>
        ))}
        <span className="repo-sub">
          {hook.secretId
            ? '已引用签名密钥'
            : hook.requiresSecret
              ? '签名密钥已失效'
              : '未设置签名密钥'}
        </span>
      </div>
      <div className="repo-bar">
        <Button
          size="sm"
          variant="secondary"
          disabled={!hook.active || ping.isPending}
          onClick={() => ping.mutate()}
        >
          测试 Ping
        </Button>
        <Button variant="secondary" size="sm" onClick={() => setEdit(true)}>
          编辑
        </Button>
        <Button size="sm" variant="ghost" aria-expanded={show} onClick={() => setShow(!show)}>
          {show ? '收起投递' : '查看投递'}
        </Button>
        <div className="ml-auto">
          <Confirm label="删除订阅" run={() => deleteGitWebhook({ client, path })}>
            确认删除 {hook.targetUrl} 的事件订阅？
          </Confirm>
        </div>
      </div>
      <Failure error={toggle.error || ping.error} />
      {ping.isSuccess && (
        <p className="repo-sub" role="status">
          Ping 已提交
        </p>
      )}
      {edit && <Editor hook={hook} close={() => setEdit(false)} />}
      {show && <Deliveries hook={hook} />}
    </article>
  );
}
