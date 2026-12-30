import type { DocumentDetail, DocumentHeader } from '@solomast/api-client';
import { useState } from 'react';
import { ChevronIcon, FileTextIcon, SearchIcon } from '../../../../shared/components/icons/glyphs';
import { StatusDot } from '../../../../shared/components/ui/badge';
import { cn } from '../../../../shared/lib/cn';
import { directory, headings, type OpenDocument } from './documents';

interface Props {
  items: DocumentHeader[];
  doc?: DocumentDetail;
  onOpen: OpenDocument;
  term: string;
  onSearch: (value: string) => void;
  loading: boolean;
}

export function DocumentTree({ items, doc, onOpen, term, onSearch, loading }: Props) {
  const [collapsed, setCollapsed] = useState(new Set<string>());
  const outline = doc
    ? headings(doc.markdown).filter(
        (h) => h.line !== 1 || h.level !== 1 || h.label !== doc.info.title,
      )
    : [];
  return (
    <nav aria-label="文档目录" className="space-y-4 text-[12.5px]">
      <label className="sm-input-shell flex h-8 w-full items-center gap-2 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] px-2 text-[var(--sm-text-muted)]">
        <SearchIcon size={14} />
        <input
          aria-label="搜索文档"
          type="search"
          className="min-w-0 flex-1 text-[12px] text-[var(--sm-text)]"
          value={term}
          maxLength={200}
          placeholder="搜索标题、路径和正文"
          onChange={(e) => onSearch(e.target.value)}
        />
      </label>
      {loading ? (
        <p className="text-[var(--sm-text-muted)]">正在查找…</p>
      ) : (
        !items.length && term && <p className="text-[var(--sm-text-muted)]">没有匹配的文档</p>
      )}
      {directory(items).map(({ label, docs }) => {
        const open = !!term || !collapsed.has(label);
        return (
          <section key={label}>
            <button
              type="button"
              aria-expanded={open}
              className="flex w-full cursor-pointer items-center gap-1.5 px-1 pb-1.5 text-left text-[12px] font-semibold"
              onClick={() =>
                setCollapsed((current) => {
                  const next = new Set(current);
                  if (!next.delete(label)) next.add(label);
                  return next;
                })
              }
            >
              <ChevronIcon size={12} direction={open ? 'down' : 'right'} />
              {label}
              <span className="sm-mono ml-auto font-normal text-[var(--sm-text-muted)]">
                {docs.length}
              </span>
            </button>
            {open &&
              docs.map((row) => (
                <button
                  type="button"
                  aria-current={row.id === doc?.info.id ? 'page' : undefined}
                  key={row.id}
                  className={cn(
                    'flex w-full cursor-pointer items-center gap-2 rounded-[var(--sm-radius-md)] px-2.5 py-[7px] text-left transition-colors',
                    row.id === doc?.info.id
                      ? 'bg-[var(--sm-bg-selected)] font-medium text-[var(--sm-tint-indigo-fg)]'
                      : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                  )}
                  title={[row.repository, row.path].filter(Boolean).join('/')}
                  onClick={() => onOpen({ doc: row.id })}
                >
                  <FileTextIcon size={14} />
                  <span className="min-w-0 flex-1 truncate">{row.title}</span>
                  {row.status === 'discussion' && <StatusDot tone="warn" />}
                </button>
              ))}
          </section>
        );
      })}
      {doc && outline.length > 0 && !term && (
        <section className="space-y-1 border-t border-[var(--sm-hairline)] pt-4">
          <h2 className="px-2 pb-1 text-[12px] font-semibold">本文目录</h2>
          {outline.map((h) => (
            <button
              type="button"
              className="block w-full cursor-pointer truncate py-1 text-left text-[12px] text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
              style={{ paddingLeft: 8 + Math.max(0, h.level - 2) * 12 }}
              key={h.line}
              title={h.label}
              onClick={() => onOpen({ doc: doc.info.id, version: doc.info.version, line: h.line })}
            >
              {h.label}
            </button>
          ))}
        </section>
      )}
    </nav>
  );
}
