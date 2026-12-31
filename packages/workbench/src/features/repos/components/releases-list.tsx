import type { GitAttachment, GitRelease } from '@solomast/api-client';
import { useMutation, useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { EmptyState } from '../../../shared/components/ui/surface-card';
import { target } from '../navigation';
import { bytes, Copy, download, errorText, MarkdownView, Pending, relative } from './common';
import { usePaging } from './paging';
import { useRepo } from './repository';

const tagStates = { matched: '一致', drifted: '已漂移', missing: '已删除', unknown: '未知' };

function shortHash(sha: string) {
  return sha.length > 16 ? `${sha.slice(0, 8)}…${sha.slice(-6)}` : sha;
}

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
    <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] px-3.5 py-2.5 first:border-t-0">
      <div className="min-w-0 flex-1 space-y-0.5">
        <div className="flex flex-wrap items-center gap-2">
          <span className="sm-mono truncate text-[12.5px] font-medium text-[var(--sm-text)]">
            {file.filename}
          </span>
          <Badge tone={file.public ? 'ok' : 'neutral'}>{file.public ? '公开' : '内部'}</Badge>
          <span className="repo-sub sm-mono text-[11.5px]">{bytes(file.sizeBytes)}</span>
        </div>
        <div className="repo-sub flex items-center gap-1 text-[11.5px]">
          <code className="sm-mono" title={file.sha256}>
            sha256: {shortHash(file.sha256)}
          </code>
          <Copy text={file.sha256} label="复制 SHA-256 校验值" iconOnly />
        </div>
        {save.error && (
          <p role="alert" className="repo-error">
            {errorText(save.error)}
          </p>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <Button
          variant="secondary"
          size="sm"
          onClick={() => save.mutate()}
          disabled={save.isPending}
        >
          {save.isPending ? '下载中…' : '下载附件'}
        </Button>
        {remove}
      </div>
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
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--sm-hairline)] pb-3">
        <h1 className="text-[18px] font-semibold">版本发布</h1>
        {tools?.create(first)}
      </div>
      {!list.data || !items || list.error ? (
        <Pending error={list.error} />
      ) : (
        <>
          {items.map((r) => {
            const files = r.attachments.filter((f) => !guest || f.public === true);
            return (
              <article
                key={r.id}
                className="repo-card grid grid-cols-1 gap-4 md:grid-cols-[184px_minmax(0,1fr)]"
              >
                <div className="space-y-1.5 border-[var(--sm-hairline)] md:border-r md:pr-4">
                  <Link
                    className="repo-link sm-mono text-[14px] font-semibold"
                    {...target(scope, 'code', { ref: r.commitOid })}
                  >
                    {r.tagName}
                  </Link>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Badge tone={r.tagState === 'matched' ? 'neutral' : 'warn'}>
                      标签{tagStates[r.tagState]}
                    </Badge>
                    <span className="repo-sub sm-mono text-[11.5px]">
                      {r.commitOid.slice(0, 7)}
                    </span>
                  </div>
                  <p className="repo-sub text-[11.5px]" title={r.publishedAt ?? r.createdAt}>
                    {relative(r.publishedAt ?? r.createdAt)}
                  </p>
                </div>

                <div className="min-w-0 space-y-3">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-[15.5px] font-semibold text-[var(--sm-text)]">{r.title}</h2>
                    <Badge tone={r.draft ? 'neutral' : 'ok'}>{r.draft ? '草稿' : '已发布'}</Badge>
                    {r.prerelease && <Badge tone="warn">预发布</Badge>}
                  </div>
                  {r.body && <MarkdownView content={r.body} path="" />}
                  {files.length > 0 && (
                    <div className="overflow-hidden rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)]">
                      {files.map((file) => (
                        <Attachment
                          key={file.id}
                          file={file}
                          releaseId={r.id}
                          remove={tools?.remove(r, file)}
                        />
                      ))}
                    </div>
                  )}
                  {tools?.actions(r)}
                </div>
              </article>
            );
          })}
          {!items.length && (
            <EmptyState title="暂无发布版本" description="发布版本可固定标签快照并提供附件下载。" />
          )}
          {controls(list.data.items.length)}
        </>
      )}
    </section>
  );
}
