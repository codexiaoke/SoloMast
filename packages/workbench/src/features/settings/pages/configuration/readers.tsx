import type { ConfigConsumer, ConfigIndex } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiBaseUrl } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { Button } from '../../../../shared/components/ui/button';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { dateLabel, muted, receipt, type Scope } from './catalog';
import { ReaderDialog } from './reader-dialog';

interface Props {
  scope: Scope;
  data: ConfigIndex;
  select: (id: string, key: string) => void;
}
export function Readers({ scope, data, select }: Props) {
  const targets = data.targets.filter(
    (t) =>
      (!scope.environment || t.environment === scope.environment) &&
      (!scope.serviceId || t.id === scope.serviceId),
  );
  const clients = data.clients.filter(
    (c) =>
      (!scope.environment || c.environment === scope.environment) &&
      (!scope.serviceId || c.serviceId === scope.serviceId),
  );
  const [dialog, setDialog] = useState<ConfigConsumer | 'issue'>();
  const { workspace } = useWorkspace();
  const api = useApiBaseUrl();
  const toast = useToastStore((s) => s.show);
  const endpoint = new URL(
    `/api/v1/workspaces/${workspace.id}/config-runtime`,
    api || window.location.origin,
  ).href;
  function copy() {
    void navigator.clipboard
      .writeText(endpoint)
      .then(() => toast('已复制接入地址'))
      .catch(() => toast('请手动复制地址'));
  }
  if (!targets.length && !clients.length)
    return (
      <EmptyState
        title="还没有可接入的服务"
        description="让项目 Agent 在环境与发布中登记服务，即可为每个实例签发独立令牌。"
        action={
          <Link
            className="text-[13px] underline"
            to="/projects/$projectId/envs"
            params={{ projectId: scope.projectId }}
          >
            查看环境与发布
          </Link>
        }
      />
    );
  return (
    <div className="space-y-5 text-[13px]">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="font-medium">应用接入</h2>
          <p className={muted}>
            一个令牌绑定一个服务实例，可拉取文件和变量，也可在运行时监听。应用回报后才会显示生效。
          </p>
        </div>
        {!!targets.length && <Button onClick={() => setDialog('issue')}>创建令牌</Button>}
      </div>
      <div className="flex flex-wrap items-center gap-2 rounded-lg bg-[var(--sm-bg-well)] p-3">
        <span className={muted}>接入地址</span>
        <code className="sm-mono min-w-0 flex-1 break-all text-xs">{endpoint}</code>
        <Button variant="ghost" size="sm" onClick={copy}>
          复制地址
        </Button>
      </div>
      {clients.length ? (
        <div className="divide-y divide-[var(--sm-hairline)] border-y border-[var(--sm-hairline)]">
          {clients.map((c) => {
            const target = data.targets.find((t) => t.id === c.serviceId);
            return (
              <div key={c.id} className="flex flex-wrap items-center gap-4 py-3">
                <div className="min-w-0 grow basis-52">
                  <p className="font-medium">
                    {c.label} · {c.environment} / {c.service}
                  </p>
                  <p className={muted}>有效至 {dateLabel(c.expiresAt)}</p>
                  <p className={muted}>
                    最近拉取 · {c.lastSeen ? dateLabel(c.lastSeen) : '暂无记录'}
                  </p>
                </div>
                <div className="min-w-0 grow basis-52">
                  <p>{receipt(c, target)}</p>
                  <p className={muted}>目标版本 · {target?.version.slice(0, 10) ?? '未知'}</p>
                  <p className={muted}>
                    上次生效 ·{' '}
                    {c.applied
                      ? `${c.applied.slice(0, 10)} · ${dateLabel(c.appliedAt)}`
                      : '尚未确认'}
                  </p>
                </div>
                {target && !scope.serviceId && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => select(scope.projectId, target.id)}
                  >
                    定位服务
                  </Button>
                )}
                <Button size="sm" variant="secondary" onClick={() => setDialog(c)}>
                  撤销
                </Button>
              </div>
            );
          })}
        </div>
      ) : (
        <p className={muted}>当前范围尚未签发令牌。</p>
      )}
      <details className="space-y-2">
        <summary className="cursor-pointer">如何接入应用</summary>
        <p className={muted}>
          将接入地址和令牌分别放入 SOLOMAST_CONFIG_URL、SOLOMAST_CONFIG_TOKEN 环境变量。
        </p>
        <p>文件和环境变量</p>
        <code className="block break-all rounded bg-[var(--sm-bg-well)] p-2">
          solomast config pull --out ./release-01
        </code>
        <p className={muted}>
          每次使用新目录。配置含引用时，加上 --bindings 指定本地 JSON 绑定文件。
        </p>
        <p>运行时监听</p>
        <p className={muted}>
          使用仓库内 Go 或 Java 客户端的 Watch / watch
          方法。应用先验证新配置，再切换运行状态。接入示例见仓库《应用配置接入》。
        </p>
      </details>
      {dialog && (
        <ReaderDialog
          projectId={scope.projectId}
          targets={targets}
          revoke={dialog === 'issue' ? undefined : dialog}
          close={() => setDialog(undefined)}
        />
      )}
    </div>
  );
}
