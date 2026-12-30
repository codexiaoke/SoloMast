import type { DocumentDetail } from '@solomast/api-client';
import { diffLines } from 'diff';
import { useMemo } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { cn } from '../../../../shared/lib/cn';
import { useDocument } from '../../api/use-documents';
import { dateLabel, headings, type OpenDocument, states } from './documents';

export function DocumentHistory({ doc, onOpen }: { doc: DocumentDetail; onOpen: OpenDocument }) {
  return (
    <ol className="divide-y divide-[var(--sm-hairline)]">
      {doc.history.map((v, i) => {
        const selected = v.version === doc.info.version;
        return (
          <li
            key={v.version}
            className="flex flex-wrap items-start justify-between gap-3 py-4 text-[13px]"
          >
            <div className="min-w-0 flex-1 basis-48 space-y-1.5 [overflow-wrap:anywhere]">
              <p className="flex flex-wrap items-center gap-2">
                <strong className="sm-mono">v{v.version}</strong>
                {!i && <span className="text-xs text-[var(--sm-tint-indigo-fg)]">最新版本</span>}
                <span className="text-xs text-[var(--sm-text-muted)]">
                  {states[v.status].label} · {v.agentName}
                </span>
              </p>
              <p>{v.summary}</p>
              <p className="text-xs text-[var(--sm-text-muted)]">
                {dateLabel(v.createdAt)} {v.commit && ` · ${v.commit.slice(0, 10)}`} ·{' '}
                {doc.reviews.filter((r) => r.version === v.version).length} 条评审
              </p>
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => onOpen({ doc: v.id, version: i ? v.version : undefined })}
            >
              {selected ? '返回正文' : `查看 v${v.version}`}
            </Button>
          </li>
        );
      })}
    </ol>
  );
}

function sectionLabels(doc: DocumentDetail) {
  const outline = new Map(headings(doc.markdown).map((h) => [h.line, h.label]));
  return new Map(
    doc.sections.map((s) => [
      s.line,
      [outline.get(s.line), states[s.status].label, s.decision, s.workItemIds.join('、')]
        .filter(Boolean)
        .join(' · '),
    ]),
  );
}

export function RevisionDiff({
  workspaceId,
  projectId,
  doc,
}: {
  workspaceId: string;
  projectId: string;
  doc: DocumentDetail;
}) {
  const prev = useDocument(workspaceId, projectId, doc.info.id, doc.info.version - 1);
  const chunks = useMemo(() => {
    if (!prev.data) return;
    let offset = 0;
    return diffLines(prev.data.markdown, doc.markdown, { maxEditLength: 3000, timeout: 300 })?.map(
      (chunk) => {
        const start = offset;
        offset += chunk.count;
        return { ...chunk, start };
      },
    );
  }, [prev.data, doc.markdown]);
  if (!prev.data) return <p>{prev.isError ? '未能加载上一版' : '正在读取上一版…'}</p>;
  const metadata = [
    ['标题', prev.data.info.title, doc.info.title],
    ['分类', prev.data.info.category, doc.info.category],
    ['状态', states[prev.data.info.status].label, states[doc.info.status].label],
    ['确认记录', prev.data.info.decision, doc.info.decision],
    ['关联工作项', prev.data.info.workItemIds.join('、'), doc.info.workItemIds.join('、')],
  ].filter(([, a, b]) => a !== b);
  const before = sectionLabels(prev.data);
  const after = sectionLabels(doc);
  const changes = [...new Set([...before.keys(), ...after.keys()])]
    .filter((line) => before.get(line) !== after.get(line))
    .sort((a, b) => a - b);
  return (
    <section className="min-w-0 space-y-4 text-[13px]">
      <h3 className="font-medium">
        v{prev.data.info.version} → v{doc.info.version} · {doc.info.summary}
      </h3>
      {metadata.map(([label, old, value]) => (
        <p key={label} className="[overflow-wrap:anywhere]">
          {label}　{old || '无'} → {value || '无'}
        </p>
      ))}
      {changes.map((line) => (
        <p key={line} className="[overflow-wrap:anywhere]">
          第 {line} 行　{before.get(line) ?? '未标注'} → {after.get(line) ?? '未标注'}
        </p>
      ))}
      {doc.markdown === prev.data.markdown ? (
        <p>正文没有改动</p>
      ) : !chunks ? (
        <p>改动较多，可在版本历史中分别查看两版全文。</p>
      ) : (
        <div className="sm-mono space-y-px text-[12px]">
          {chunks.map((chunk) => (
            <pre
              key={chunk.start}
              className={cn(
                'flex gap-2 whitespace-pre-wrap px-2 py-1 [overflow-wrap:anywhere]',
                chunk.added
                  ? 'bg-[var(--sm-tint-emerald-bg)] text-[var(--sm-tint-emerald-fg)]'
                  : chunk.removed
                    ? 'bg-[var(--sm-tint-coral-bg)] text-[var(--sm-tint-coral-fg)]'
                    : 'text-[var(--sm-text-muted)]',
              )}
            >
              <span>{chunk.added ? '+' : chunk.removed ? '−' : ' '}</span>
              <span className="min-w-0">{chunk.value}</span>
            </pre>
          ))}
        </div>
      )}
    </section>
  );
}
