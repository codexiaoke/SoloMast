import {
  type GitWebhook,
  listGitWebhookDeliveries,
  retryGitWebhookDelivery,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { Failure } from '../../components/action';
import { Pending } from '../../components/common';
import { usePaging } from '../../components/paging';
import { useMemberRepo } from '../../components/repository';

export function Deliveries({ hook }: { hook: GitWebhook }) {
  const { reader, scope, client } = useMemberRepo();
  const { query, controls } = usePaging();
  const path = { ...scope, webhookId: hook.id };
  const list = useQuery({
    queryKey: [...reader.key, 'deliveries', hook.id, query],
    queryFn: ({ signal }) => listGitWebhookDeliveries({ client, path, query, signal }),
    refetchInterval: (q) =>
      q.state.data?.items.some((item) => item.status === 'queued') ? 3000 : 15000,
  });
  const retry = useRepoAction(scope, (deliveryId: string) =>
    retryGitWebhookDelivery({ client, path: { ...path, deliveryId } }),
  );
  if (!list.data || list.error) return <Pending error={list.error} />;
  return (
    <section className="repo-well space-y-2">
      <h3>投递历史</h3>
      <p className="repo-sub">显示尝试次数和最近一次结果。</p>
      <Failure error={retry.error} />
      {list.data.items.map((d) => (
        <div key={d.id} className="repo-row space-y-2">
          <div className="repo-bar">
            <strong className="sm-mono">{d.eventType}</strong>
            <Badge
              tone={d.status === 'failed' ? 'error' : d.status === 'succeeded' ? 'ok' : 'neutral'}
            >
              {{ queued: '排队中', succeeded: '成功', failed: '失败' }[d.status]}
            </Badge>
            <span className="sm-mono repo-sub">
              {new Date(d.updatedAt).toLocaleString('zh-CN')} · 尝试 {d.attempts} 次
            </span>
            {d.status === 'failed' && (
              <Button
                className="ml-auto"
                size="sm"
                variant="secondary"
                disabled={!hook.active || retry.isPending}
                onClick={() => retry.mutate(d.id)}
              >
                手动重试
              </Button>
            )}
          </div>
          {d.attempts > 0 && (
            <p className="sm-mono">
              HTTP {d.lastStatusCode || '无响应'} · {d.durationMs} ms
            </p>
          )}
          {d.lastResponseSummary && (
            <p className="repo-sub whitespace-pre-wrap">{d.lastResponseSummary}</p>
          )}
          {d.lastError && <p className="repo-error">{d.lastError}</p>}
        </div>
      ))}
      {!list.data.items.length && <p>暂无投递</p>}
      {controls(list.data.items.length)}
    </section>
  );
}
