import type { DocumentDetail, DocumentHeader } from '@solomast/api-client';
import { lazy, memo, Suspense } from 'react';
import { BranchIcon, ClockIcon } from '../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { cn } from '../../../../shared/lib/cn';
import { DocumentHistory, RevisionDiff } from './document-history';
import { DocumentReviews, LinkedItems } from './document-links';
import { dateLabel, linkedTasks, type OpenDocument, type ReaderSearch, states } from './documents';

const Body = lazy(() => import('./document-body'));

interface Props extends Omit<ReaderSearch, 'doc'> {
  doc: DocumentDetail;
  workspaceId: string;
  projectId: string;
  items: DocumentHeader[];
  onOpen: OpenDocument;
}

function download(doc: DocumentDetail) {
  const a = document.createElement('a');
  const url = URL.createObjectURL(
    new Blob([doc.markdown], { type: 'text/markdown;charset=utf-8' }),
  );
  a.href = url;
  a.download = doc.info.path.split('/').pop() || 'document.md';
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export const DocumentReader = memo(function DocumentReader(props: Props) {
  const { doc, items, onOpen: open, line, version } = props;
  const tab = props.tab === 'diff' && doc.info.version === 1 ? 'read' : (props.tab ?? 'read');
  const toast = useToastStore((s) => s.show);
  const { info, history } = doc;
  const state = states[info.status];
  const old = info.version !== history[0]?.version;
  const reviewCount = doc.reviews.filter((r) => r.version === info.version).length;
  const tabs = [
    ['read', '正文'],
    ['reviews', `评审意见 · ${reviewCount}`],
    ['work', `工作项 · ${linkedTasks(doc).length}`],
    ['history', '版本历史'],
    ...(info.version > 1 ? [['diff', '版本对比']] : []),
  ] as [NonNullable<ReaderSearch['tab']> | 'read', string][];
  function copy(value: string) {
    if (!navigator.clipboard) {
      toast('无法访问剪贴板');
      return;
    }
    void navigator.clipboard.writeText(value).then(
      () => toast('已复制'),
      () => toast('无法访问剪贴板'),
    );
  }
  return (
    <article className="mx-auto min-w-0 max-w-[840px] space-y-5 pb-20">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--sm-text-muted)]">
        <span className="flex min-w-0 items-center gap-2">
          {info.repository ? <BranchIcon size={13} /> : null}
          <span className="truncate" title={info.repository || 'SoloMast 托管'}>
            {info.repository || 'SoloMast 托管'}
          </span>
          <span>/</span>
          <span className="sm-mono truncate" title={info.path}>
            {info.path}
          </span>
          {info.commit && (
            <span title={info.commit} className="sm-mono">
              {info.commit.slice(0, 8)}
            </span>
          )}
        </span>
        <div className="flex flex-wrap gap-1">
          <Button size="sm" variant="ghost" onClick={() => copy(doc.markdown)}>
            复制正文
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              const url = new URL(window.location.href);
              url.searchParams.set('doc', info.id);
              url.searchParams.set('version', String(info.version));
              copy(url.toString());
            }}
          >
            复制链接
          </Button>
          <Button size="sm" variant="ghost" onClick={() => download(doc)}>
            导出 Markdown
          </Button>
        </div>
      </div>
      <header className="space-y-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="text-[23px] font-semibold leading-tight tracking-tight [overflow-wrap:anywhere]">
            {info.title}
          </h2>
          <Badge tone={state.tone}>{state.label}</Badge>
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--sm-text-muted)]">
          <span className="sm-mono">v{info.version}</span>·<span>{info.agentName} 记录</span>·
          <ClockIcon size={12} />
          <time dateTime={info.createdAt}>{dateLabel(info.createdAt)}</time>
          {old && (
            <Button size="sm" variant="secondary" onClick={() => open({ doc: info.id })}>
              返回最新版
            </Button>
          )}
        </div>
        {info.decision && (
          <p className="text-[13px] text-[var(--sm-text-muted)] [overflow-wrap:anywhere]">
            确认记录 · {info.decision}
          </p>
        )}
      </header>
      <nav
        aria-label="文档视图"
        className="flex flex-wrap gap-x-5 border-b border-[var(--sm-hairline)]"
      >
        {tabs.map(([id, label]) => (
          <button
            type="button"
            key={id}
            aria-pressed={tab === id}
            onClick={() =>
              open({ doc: info.id, version, line, tab: id === 'read' ? undefined : id })
            }
            className={cn(
              'cursor-pointer border-b-2 py-2 text-[12.5px] font-medium',
              tab === id
                ? 'border-[var(--sm-focus-ring)] text-[var(--sm-text)]'
                : 'border-transparent text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]',
            )}
          >
            {label}
          </button>
        ))}
      </nav>
      {tab === 'read' && (
        <Suspense fallback={<p>正在读取正文…</p>}>
          <Body doc={doc} items={items} line={line} onOpen={open} />
        </Suspense>
      )}
      {tab === 'reviews' && <DocumentReviews doc={doc} onOpen={open} />}
      {tab === 'work' && <LinkedItems {...props} onOpen={open} />}
      {tab === 'history' && <DocumentHistory doc={doc} onOpen={open} />}
      {tab === 'diff' && info.version > 1 && <RevisionDiff {...props} />}
    </article>
  );
});
