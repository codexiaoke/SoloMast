import {
  deleteGitMirror,
  detachGitPullMirror,
  type GitMirror,
  triggerGitMirrorSync,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { mirrorListOptions } from '../../api/workspace';
import { Confirm, Failure } from '../../components/action';
import { Pending } from '../../components/common';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { Editor } from './editor';
import { Report } from './report';

const statuses = {
  idle: '空闲',
  queued: '排队中',
  syncing: '同步中',
  paused: '已暂停',
  failed: '失败',
};
export function RepoMirrorsPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props} adminOnly>
      <Mirrors />
    </WorkspaceRepo>
  );
}
function Mirrors() {
  const { scope, client } = useMemberRepo();
  const [create, setCreate] = useState(false);
  const list = useQuery({
    ...mirrorListOptions(client, scope),
    refetchInterval: (q) => (q.state.data?.items.some((m) => m.activeOperationId) ? 3000 : 15000),
  });
  if (!list.data || list.error) return <Pending error={list.error} />;
  const pull = list.data.items.find((m) => m.enabled && m.direction === 'pull');
  return (
    <>
      <div className="repo-bar justify-between">
        <h1 className="repo-heading">镜像同步</h1>
        <Button onClick={() => setCreate(true)}>新建镜像</Button>
      </div>
      {pull && (
        <div className="repo-well repo-bar justify-between text-[var(--sm-tint-amber-fg)]">
          当前仓库处于拉取镜像只读模式
          <Confirm
            label="解除拉取镜像"
            run={() =>
              detachGitPullMirror({
                client,
                path: { ...scope, mirrorId: pull.id },
                body: { deleteMirror: false },
              })
            }
          >
            将停用来自 {pull.remoteUrl} 的同步，保留已有同步基准并恢复仓库可写状态。
          </Confirm>
        </div>
      )}
      {create && <Editor close={() => setCreate(false)} />}
      {list.data.items.map((m) => (
        <Mirror key={m.id} mirror={m} />
      ))}
      {!list.data.items.length && <p className="repo-card">暂无镜像</p>}
    </>
  );
}
function Mirror({ mirror: m }: { mirror: GitMirror }) {
  const { scope, client } = useMemberRepo();
  const path = { ...scope, mirrorId: m.id };
  const [edit, setEdit] = useState(false);
  const sync = useRepoAction(scope, () => triggerGitMirrorSync({ client, path, body: {} }));
  const busy = !!m.activeOperationId || m.status === 'queued' || m.status === 'syncing';
  return (
    <article className="repo-card repo-stack">
      <div className="repo-bar">
        <h2>{m.direction === 'pull' ? '拉取 Pull' : '推送 Push'}</h2>
        <Badge tone={m.enabled ? 'ok' : 'neutral'}>{m.enabled ? '已启用' : '已停用'}</Badge>
        <Badge tone={m.status === 'failed' ? 'error' : m.status === 'paused' ? 'warn' : 'neutral'}>
          {statuses[m.status]}
        </Badge>
        <span className="repo-sub sm-mono">
          {m.syncIntervalMinutes ? `每 ${m.syncIntervalMinutes} 分钟` : '手动同步'}
        </span>
      </div>
      <p className="sm-mono">{m.remoteUrl}</p>
      <p className="repo-sub sm-mono">
        {m.lastSyncedAt
          ? `最近同步 ${new Date(m.lastSyncedAt).toLocaleString('zh-CN')}`
          : '尚未同步'}{' '}
        {m.lastResult &&
          ` · 已应用 ${m.lastResult.applied.length} 项${m.lastResult.partial ? '（部分完成）' : ''}`}
      </p>
      {(m.lastErrorMessage || m.lastErrorCode) && (
        <p className="repo-error">{m.lastErrorMessage || m.lastErrorCode}</p>
      )}
      <div className="repo-bar">
        <Button
          size="sm"
          disabled={!m.enabled || busy || sync.isPending}
          onClick={() => sync.mutate()}
        >
          立即同步
        </Button>
        <Button size="sm" variant="secondary" disabled={busy} onClick={() => setEdit(true)}>
          编辑
        </Button>
        {m.direction === 'pull' && m.enabled ? (
          <span className="repo-sub">删除前请先解除拉取镜像</span>
        ) : (
          !busy && (
            <Confirm label="删除镜像" run={() => deleteGitMirror({ client, path })}>
              删除与 {m.remoteUrl} 的同步关系，保留双方仓库。
            </Confirm>
          )
        )}
      </div>
      <Failure error={sync.error} />
      {edit && <Editor mirror={m} close={() => setEdit(false)} />}
      {m.lastResult && (
        <Report
          key={JSON.stringify([m.lastResult.reportDigest, m.status, m.updatedAt])}
          mirror={m}
          result={m.lastResult}
        />
      )}
    </article>
  );
}
