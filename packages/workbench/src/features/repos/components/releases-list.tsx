import type { GitAttachment, GitRelease } from '@solomast/api-client';
import { useMutation, useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { target } from '../navigation';
import { bytes, Copy, download, errorText, MarkdownView, Pending } from './common';
import { usePaging } from './paging';
import { useRepo } from './repository';

const tagStates = { matched: '一致', drifted: '已漂移', missing: '已删除', unknown: '未知' };

function Attachment({
  releaseId,
  file,
  remove,
}: {
  releaseId: string;
  file: GitAttachment;
  remove?: ReactNode;
}) {
  const { reader } = useRepo();
  const save = useMutation({
    mutationKey: [...reader.key, 'attachment', releaseId, file.id],
    meta: reader.meta,
    gcTime: 0,
    mutationFn: async () => download(await reader.attachment(releaseId, file.id), file.filename),
  });
  return (
    <div className="repo-row space-y-1">
      <div className="repo-bar">
        <span className="font-medium">{file.filename}</span>
        <Badge tone={file.public ? 'ok' : 'neutral'}>{file.public ? '公开' : '内部'}</Badge>
        <span className="repo-sub sm-mono">{bytes(file.sizeBytes)}</span>
        <Button
          className="ml-auto"
          variant="secondary"
          size="sm"
          onClick={() => save.mutate()}
          disabled={save.isPending}
        >
          {save.isPending ? '下载中…' : '下载附件'}
        </Button>
        {remove}
      </div>
      <div className="repo-bar repo-sub">
        <code className="sm-mono break-all">SHA-256 {file.sha256}</code>
        <Copy text={file.sha256} label="复制校验值" />
      </div>
      {save.error && (
        <p role="alert" className="repo-error">
          {errorText(save.error)}
        </p>
      )}
    </div>
  );
}

interface Management {
  create: (first: () => void) => ReactNode;
  actions: (r: GitRelease) => ReactNode;
  remove: (r: GitRelease, f: GitAttachment) => ReactNode;
}
export function Releases({ manage }: { manage?: Management }) {
  const { reader, scope } = useRepo();
  const { query, first, controls } = usePaging();
  const list = useQuery(reader.releases(query.limit, query.offset));
  const guest = scope.mode === 'public';
  const tools = guest ? undefined : manage;
  const items = list.data?.items.filter((r) => !guest || r.draft === false);
  return (
    <section className="repo-stack">
      <div className="repo-bar justify-between">
        <h1 className="repo-heading">版本发布</h1>
        {tools?.create(first)}
      </div>
      {!list.data || !items || list.error ? (
        <Pending error={list.error} />
      ) : (
        <>
          {items.map((r) => (
            <article key={r.id} className="repo-card space-y-3">
              <div className="repo-bar">
                <h2>{r.title}</h2>
                <Badge tone={r.draft ? 'neutral' : 'ok'}>{r.draft ? '草稿' : '已发布'}</Badge>
                {r.prerelease && <Badge tone="warn">预发布</Badge>}
                <span className="ml-auto repo-sub sm-mono">
                  {new Date(r.publishedAt ?? r.createdAt).toLocaleString('zh-CN')}
                </span>
              </div>
              <div className="repo-bar">
                <Link
                  className="sm-mono repo-link"
                  {...target(scope, 'code', { ref: r.commitOid })}
                >
                  {r.tagName} · {r.commitOid.slice(0, 8)}
                </Link>
                <Badge tone={r.tagState === 'matched' ? 'neutral' : 'warn'}>
                  标签{tagStates[r.tagState]}
                </Badge>
              </div>
              {r.body && <MarkdownView content={r.body} path="" />}
              {r.attachments
                .filter((f) => !guest || f.public === true)
                .map((file) => (
                  <Attachment
                    key={file.id}
                    file={file}
                    releaseId={r.id}
                    remove={tools?.remove(r, file)}
                  />
                ))}
              {tools?.actions(r)}
            </article>
          ))}
          {!items.length && <p className="repo-card">暂无发布版本</p>}
          {controls(list.data.items.length)}
        </>
      )}
    </section>
  );
}
