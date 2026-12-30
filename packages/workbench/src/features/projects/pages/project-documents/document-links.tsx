import type { DocumentDetail } from '@solomast/api-client';
import { Link } from '@tanstack/react-router';
import { useWorkItems } from '../../../../core/work-items-api';
import { WorkItemMeta } from '../../../../shared/components/ui/work-item-meta';
import { dateLabel, headings, linkedTasks, type OpenDocument, reviewStates } from './documents';

interface Props {
  doc: DocumentDetail;
  onOpen: OpenDocument;
}

export function DocumentReviews({ doc, onOpen }: Props) {
  const reviews = doc.reviews.filter((row) => row.version === doc.info.version);
  const outline = headings(doc.markdown);
  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {!reviews.length && (
        <p className="py-8 text-center text-[13px] text-[var(--sm-text-muted)]">
          本版本暂无评审意见
        </p>
      )}
      {reviews.map((row) => (
        <article
          className="space-y-2 py-4 text-[13px] leading-relaxed [overflow-wrap:anywhere]"
          key={row.id}
        >
          <header className="flex flex-wrap items-center gap-2 text-xs text-[var(--sm-text-muted)]">
            <strong className="text-[var(--sm-text)]">{row.agentName}</strong>
            <time dateTime={row.createdAt}>{dateLabel(row.createdAt)}</time>
            {row.line ? (
              <button
                type="button"
                className="cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline"
                onClick={() => onOpen({ doc: doc.info.id, version: row.version, line: row.line })}
              >
                § {outline.find((h) => h.line === row.line)?.label ?? `第 ${row.line} 行`}
              </button>
            ) : (
              <span>全文</span>
            )}
            <span className="ml-auto">{reviewStates[row.status]}</span>
          </header>
          <p className="whitespace-pre-wrap">{row.body}</p>
          {row.resolution && (
            <p className="border-l-2 border-[var(--sm-focus-ring)] pl-3 text-[var(--sm-text-muted)]">
              {row.resolvedBy} 记录 · {row.resolution}
            </p>
          )}
        </article>
      ))}
    </div>
  );
}

export function LinkedItems({
  workspaceId,
  projectId,
  doc,
  onOpen,
}: Props & { workspaceId: string; projectId: string }) {
  const query = useWorkItems(workspaceId, { projectId });
  const ids = linkedTasks(doc);
  if (!ids.length)
    return (
      <p className="py-8 text-center text-[13px] text-[var(--sm-text-muted)]">本版本未关联工作项</p>
    );
  if (!query.data) return <p>{query.isError ? '工作项加载失败' : '正在读取工作项…'}</p>;
  const outline = headings(doc.markdown);
  return (
    <div className="divide-y divide-[var(--sm-hairline)]">
      {ids.map((id) => {
        const item = query.data.find((row) => row.id === id);
        return (
          <div key={id} className="flex flex-wrap items-center gap-2 py-4 text-[13px]">
            <div className="flex min-w-0 flex-1 basis-48 flex-col items-start gap-1 [overflow-wrap:anywhere]">
              {item ? (
                <Link
                  to="/projects/$projectId/work-items"
                  params={{ projectId }}
                  search={{ item: id }}
                  className="font-medium hover:underline"
                >
                  {item.title}
                </Link>
              ) : (
                <span>工作项已不可用 · {id}</span>
              )}
              {doc.sections
                .filter((s) => s.workItemIds.includes(id))
                .map((s) => (
                  <button
                    key={s.line}
                    type="button"
                    onClick={() =>
                      onOpen({ doc: doc.info.id, version: doc.info.version, line: s.line })
                    }
                    className="cursor-pointer text-xs text-[var(--sm-text-muted)] hover:underline"
                  >
                    § {outline.find((h) => h.line === s.line)?.label}
                  </button>
                ))}
            </div>
            {item && <WorkItemMeta item={item} />}
          </div>
        );
      })}
    </div>
  );
}
