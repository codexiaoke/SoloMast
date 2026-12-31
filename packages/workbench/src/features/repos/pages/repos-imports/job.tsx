import {
  cancelGitImport,
  type GitImport,
  getGitImport,
  retryGitImport,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useEffect, useRef, useState } from 'react';
import { useApiClient } from '../../../../core/api-context';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { Failure } from '../../components/action';
import { Pending, relative } from '../../components/common';
import { MissingLfs } from '../../components/missing-lfs';

const labels = {
  queued: '排队中',
  running: '迁入中',
  partial: '待处理',
  succeeded: '已完成',
  failed: '已失败',
  canceled: '已取消',
};
export const active = (job: GitImport) => job.status === 'queued' || job.status === 'running';
export function Job({ job }: { job: GitImport }) {
  const client = useApiClient();
  const cache = useQueryClient();
  const [show, setShow] = useState(false);
  const { workspaceId, importId } = job;
  const path = { workspaceId, importId };
  const key = [workspaceId, 'repos', 'imports'];
  const previous = useRef(job.status);
  // A completed import becomes visible in the repository list only after publication.
  useEffect(() => {
    if (previous.current !== 'succeeded' && job.status === 'succeeded') {
      void cache.invalidateQueries({ queryKey: [workspaceId, 'repos', 'list'] });
    }
    previous.current = job.status;
  }, [cache, workspaceId, job.status]);
  const detail = useQuery({
    queryKey: [...key, importId, job.updatedAt],
    enabled: show,
    queryFn: ({ signal }) => getGitImport({ client, path, signal }),
    refetchInterval: (q) => (q.state.data && active(q.state.data) ? 3000 : false),
    gcTime: 0,
  });
  const change = useMutation({
    mutationKey: [...key, importId],
    mutationFn: (cancel: boolean) =>
      cancel ? cancelGitImport({ client, path }) : retryGitImport({ client, path }),
    onSuccess: () => cache.invalidateQueries({ queryKey: key }),
  });
  const item = show && detail.data ? detail.data : job;
  const v = item.verification;
  return (
    <article className="repo-card space-y-3">
      <div className="repo-bar">
        <h2>{item.targetName}</h2>
        <Badge
          tone={
            item.status === 'succeeded'
              ? 'ok'
              : item.status === 'failed'
                ? 'error'
                : item.status === 'partial'
                  ? 'warn'
                  : 'neutral'
          }
        >
          {labels[item.status]}
        </Badge>
        {item.status === 'running' &&
          (item.currentStep === 'publishing' ? '正在发布仓库' : '拉取并校验中')}
        <span className="repo-sub sm-mono ml-auto">{relative(item.updatedAt)}</span>
      </div>
      <p className="repo-sub sm-mono">
        {item.sourceUrl} · {item.defaultBranch}
      </p>
      {(item.errorMessage || item.errorCode) && (
        <p className="repo-error">{item.errorMessage || item.errorCode}</p>
      )}
      {v && <MissingLfs items={v.missingLfs} />}
      <div className="repo-bar">
        {item.repositoryId && item.status === 'succeeded' && (
          <Link className="repo-link" to={`/repos/${item.repositoryId}`}>
            查看仓库
          </Link>
        )}
        <Button variant="secondary" size="sm" aria-expanded={show} onClick={() => setShow(!show)}>
          {show ? '收起详情' : '任务详情'}
        </Button>
        {active(item) && item.currentStep !== 'publishing' && (
          <Button
            variant="danger-outline"
            size="sm"
            disabled={change.isPending}
            onClick={() => change.mutate(true)}
          >
            取消迁入
          </Button>
        )}
        {['failed', 'canceled', 'partial'].includes(item.status) && (
          <Button size="sm" disabled={change.isPending} onClick={() => change.mutate(false)}>
            重试
          </Button>
        )}
      </div>
      <Failure error={change.error} />
      {show &&
        (!detail.data || detail.error ? (
          <Pending error={detail.error} />
        ) : (
          <div className="repo-well space-y-1 sm-mono">
            {item.selectedBranches.length} 分支 · {item.selectedTags.length} 标签
            {v && (
              <>
                <p>
                  完整性检查{v.fsckPassed ? '通过' : '未通过'} · {v.submodules.length} 个子模块
                </p>
                {v.submodules.map((s) => (
                  <p key={s.commitOid + s.path}>子模块 {s.path}</p>
                ))}
                {v.driftedRefs.map((r) => (
                  <p className="repo-error" key={r.name}>
                    引用漂移 {r.name} · {r.expectedOid} → {r.currentOid}
                  </p>
                ))}
              </>
            )}
          </div>
        ))}
    </article>
  );
}
