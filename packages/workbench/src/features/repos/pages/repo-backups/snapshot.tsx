import { type GitBackup, verifyGitBackup } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { Failure } from '../../components/action';
import { bytes } from '../../components/common';
import { useMemberRepo } from '../../components/repository';
import { Restore } from './restore';

const labels = {
  ready: '就绪',
  queued: '排队中',
  running: '备份中',
  failed: '失败',
  corrupted: '已损坏',
};
const triggers = { manual: '手动', scheduled: '定时', pre_restore: '覆盖前自动备份' };
export function Snapshot({ backup: b }: { backup: GitBackup }) {
  const { client, scope } = useMemberRepo();
  const [open, setOpen] = useState(false);
  const [restored, setRestored] = useState('');
  const verify = useRepoAction(scope, () =>
    verifyGitBackup({ client, path: { ...scope, backupId: b.id } }),
  );
  const v = verify.data ?? b.verification;
  const m = b.manifest;
  return (
    <article className="repo-card space-y-3">
      <div className="repo-bar">
        <h2 className="sm-mono">{b.id}</h2>
        <Badge
          tone={
            b.status === 'ready'
              ? 'ok'
              : b.status === 'corrupted' || b.status === 'failed'
                ? 'error'
                : 'neutral'
          }
        >
          {labels[b.status]}
        </Badge>
        <span>{triggers[b.triggerKind]}</span>
        <span className="repo-sub sm-mono ml-auto">
          {new Date(b.createdAt).toLocaleString('zh-CN')} · {bytes(b.sizeBytes)}
        </span>
      </div>
      {m && (
        <details className="repo-sub">
          <summary className="cursor-pointer">
            {m.refs.length} 个引用 · {m.attachments.length} 个附件 · {m.lfsObjects.length} 个 LFS
            对象 · {m.metadataSha256 ? '含协作元数据' : '无协作元数据摘要'}
          </summary>
          <p className="sm-mono">仓库包 SHA-256 {m.bundleSha256}</p>
          {m.metadataSha256 && <p className="sm-mono">协作元数据 SHA-256 {m.metadataSha256}</p>}
          {m.notes?.map((note) => (
            <p key={note}>{note}</p>
          ))}
        </details>
      )}
      <div className="repo-bar">
        <Badge tone={!v ? 'neutral' : v.valid ? 'ok' : 'error'}>
          {!v ? '待校验' : v.valid ? '校验通过' : '校验失败'}
        </Badge>
        {b.verifiedAt && (
          <span className="repo-sub sm-mono">{new Date(b.verifiedAt).toLocaleString('zh-CN')}</span>
        )}
        {['ready', 'corrupted'].includes(b.status) && (
          <Button
            className="ml-auto"
            size="sm"
            variant="secondary"
            disabled={verify.isPending}
            onClick={() => verify.mutate()}
          >
            {verify.isPending ? '校验中…' : '完整性校验演练'}
          </Button>
        )}
        {b.status === 'ready' && v?.valid && (
          <Button size="sm" disabled={verify.isPending} onClick={() => setOpen(true)}>
            恢复
          </Button>
        )}
      </div>
      {v && (
        <p className="repo-sub sm-mono" role="status">
          fsck {v.fsckPassed ? '通过' : '失败'} · 校验和{v.checksumMatches ? '一致' : '不一致'} ·{' '}
          {v.refCount} 个引用 · 抽检 {v.sampledBlobCount} 个文件 {v.errors.join(' · ')}
        </p>
      )}
      <Failure error={verify.error} />
      {b.errorMessage && <p className="repo-error">{b.errorMessage}</p>}
      {open && (
        <Restore
          backup={b}
          close={() => setOpen(false)}
          done={(id) => {
            setRestored(id);
            setOpen(false);
          }}
        />
      )}
      {restored && (
        <Link className="repo-link" to={`/repos/${restored}`}>
          查看恢复后的仓库
        </Link>
      )}
    </article>
  );
}
