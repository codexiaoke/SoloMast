import {
  controlGitService,
  type GitHostDiagnostics,
  type GitServiceOperation,
} from '@solomast/api-client';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { gitHostLabel } from '../../../../../core/repo-space-types';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { gitBytes, useGitHost } from '../../../../repos';

const labels = { start: '启动', stop: '停止', restart: '重启' };
type Action = GitServiceOperation['action'];
export function GitServiceCard() {
  const { workspace, user } = useWorkspace();
  const { service, diagnostics } = useGitHost(workspace.id, true);
  const admin = user?.role === 'super_admin';
  const host = admin && !diagnostics.error ? diagnostics.data : undefined;
  const info = service.data ?? host;
  return (
    <article className="space-y-4 rounded-xl border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-stage)] p-4 text-[13px] tabular-nums shadow-[var(--sm-rim-top)]">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="text-[15px] font-semibold">SoloMast Git 托管引擎</h2>
        <Badge tone={info?.state === 'running' ? 'ok' : 'neutral'}>
          {service.isLoading ? '正在查询…' : gitHostLabel(info?.state)}
        </Badge>
        <code className="sm-mono text-[var(--sm-text-muted)]">solomast git serve</code>
        <Link className="ml-auto text-[var(--sm-tint-indigo-fg)] hover:underline" to="/repos">
          进入代码仓库 →
        </Link>
      </div>
      {service.error && <p role="alert">暂时无法获取最新服务状态</p>}
      {info && (
        <div className="flex flex-wrap gap-2">
          <span>服务入口</span>
          <Badge>HTTP {info.httpEnabled ? '已启用' : '已停用'}</Badge>
          <Badge>SSH {info.sshEnabled ? '已启用' : '已停用'}</Badge>
          <Badge>LFS {info.lfsEnabled ? '已启用' : '已停用'}</Badge>
        </div>
      )}
      {host ? (
        <Diagnostics host={host} />
      ) : (
        <p className="text-[var(--sm-text-muted)]">
          {!admin
            ? '完整诊断与服务控制仅对超级管理员开放。'
            : diagnostics.isLoading
              ? '正在诊断…'
              : '完整诊断暂不可用'}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {admin && (
          <Controls
            key={workspace.id}
            busy={
              !host ||
              !!service.error ||
              !!host.pendingPushes ||
              !!host.activeTransfers ||
              !!service.data?.activeTransfers
            }
          />
        )}
        <Button
          className="ml-auto"
          variant="ghost"
          onClick={() => {
            void service.refetch();
            if (admin) void diagnostics.refetch();
          }}
        >
          刷新状态
        </Button>
      </div>
    </article>
  );
}
function Diagnostics({ host: d }: { host: GitHostDiagnostics }) {
  const pct = (100 * d.storageAvailableBytes) / Math.max(1, d.storageTotalBytes);
  return (
    <div className="space-y-3 rounded-lg bg-[var(--sm-bg-well)] p-3">
      <div className="flex flex-wrap items-center gap-4">
        <span className="sm-mono">{d.gitVersion}</span>
        <Badge tone={d.hooksHealthy ? 'ok' : 'error'}>
          Hook {d.hooksHealthy ? '正常' : '异常'}
        </Badge>
        <span>活跃传输 {d.activeTransfers}</span>
        <span>在途推送 {d.pendingPushes}</span>
        <span className="sm-mono ml-auto text-xs text-[var(--sm-text-muted)]">
          {new Date(d.checkedAt).toLocaleString('zh-CN')}
        </span>
      </div>
      <p>
        可用空间{' '}
        <span className="sm-mono">
          {gitBytes(d.storageAvailableBytes)} / {gitBytes(d.storageTotalBytes)}
        </span>
      </p>
      <div className="h-1.5 overflow-hidden rounded-full bg-[var(--sm-bg-pill)]">
        <div
          className="h-full bg-[var(--sm-tint-cyan-fg)]"
          style={{ width: `${Math.min(100, pct)}%` }}
        />
      </div>
      <p className="text-xs text-[var(--sm-text-muted)]">诊断未提供存储路径和监听地址。</p>
    </div>
  );
}
function Controls({ busy }: { busy: boolean }) {
  const client = useApiClient();
  const cache = useQueryClient();
  const { workspace } = useWorkspace();
  const [action, setAction] = useState<Action>();
  const [checked, setChecked] = useState(false);
  const control = useMutation({
    mutationKey: [workspace.id, 'repos', 'service', 'control'],
    mutationFn: (body: GitServiceOperation) => controlGitService({ client, body }),
    onSuccess: () => setAction(undefined),
    onSettled: () => {
      // Both the sidebar and the host diagnostics must reflect completed operations.
      for (const key of ['service', 'diagnostics'])
        void cache.invalidateQueries({ queryKey: [workspace.id, 'repos', key] });
    },
  });
  const error = control.error && (
    <p role="alert" className="text-[var(--sm-tint-coral-fg)]">
      操作失败，请刷新状态后重试。
    </p>
  );
  const close = () => {
    if (!control.isPending) {
      setAction(undefined);
      control.reset();
    }
  };
  return (
    <>
      {(['start', 'restart', 'stop'] as const).map((id) => (
        <Button
          key={id}
          variant={id === 'stop' ? 'danger-outline' : 'secondary'}
          disabled={control.isPending}
          onClick={() => {
            control.reset();
            setChecked(false);
            if (id !== 'start' || busy) setAction(id);
            else control.mutate({ action: id, confirmInterruption: false });
          }}
        >
          {labels[id]}
        </Button>
      ))}
      {!action && error}
      {action && (
        <Modal
          open
          title={`确认${labels[action]} Git 服务`}
          onClose={close}
          footer={
            <>
              <Button variant="ghost" disabled={control.isPending} onClick={close}>
                取消
              </Button>
              <Button
                variant="danger-outline"
                disabled={!checked || control.isPending}
                onClick={() => control.mutate({ action, confirmInterruption: checked })}
              >
                确认{labels[action]}
              </Button>
            </>
          }
        >
          <p>此操作影响主机上的所有仓库，可能中断正在进行的传输和推送。</p>
          <label className="mt-3 flex items-center gap-2">
            <input
              type="checkbox"
              className="size-4 appearance-none rounded border border-[var(--sm-hairline-strong)] checked:bg-[var(--sm-focus-ring)] checked:shadow-[inset_0_0_0_3px_var(--sm-bg-stage)]"
              checked={checked}
              disabled={control.isPending}
              onChange={(e) => setChecked(e.target.checked)}
            />
            我确认允许中断传输和推送
          </label>
          {error}
        </Modal>
      )}
    </>
  );
}
