import type { ProjectMemory } from '@solomast/api-client';
import { useState } from 'react';

import type { ProjectRecord } from '../../../../../core/workbench-store';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { ListRowsSkeleton } from '../../../../../shared/components/ui/skeleton';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const MEMORY_KIND_LABELS: Record<ProjectMemory['kind'], string> = {
  idea_origin: '立项来源',
  research_report: '调研参考',
  decision: '架构决策',
  handoff: '交接说明',
  note: '项目笔记',
};

const CREATE_KIND_OPTIONS = [
  { id: 'handoff', label: '交接说明' },
  { id: 'decision', label: '架构决策' },
  { id: 'note', label: '项目笔记' },
] as const;

export interface HandoverSectionProps {
  project: ProjectRecord;
  memories: readonly ProjectMemory[];
  loadingMemories: boolean;
  savingMemory: boolean;
  onAddMemory: (input: {
    kind: 'handoff' | 'decision' | 'note';
    title: string;
    content: string;
  }) => void;
}

/** Focused project memory timeline paired with a compact inline note composer. */
export function HandoverSection({
  memories,
  loadingMemories,
  savingMemory,
  onAddMemory,
}: HandoverSectionProps) {
  const [kind, setKind] = useState<'handoff' | 'decision' | 'note'>('handoff');
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const cleanedContent = content.trim();
    if (!cleanedContent || savingMemory) return;
    const cleanedTitle =
      title.trim() ||
      (kind === 'handoff' ? '交接说明' : kind === 'decision' ? '架构决策' : '项目笔记');
    onAddMemory({ kind, title: cleanedTitle, content: cleanedContent });
    setTitle('');
    setContent('');
  };

  return (
    <div className="grid grid-cols-1 gap-6 xl:grid-cols-[minmax(0,1.45fr)_minmax(0,0.9fr)]">
      <div className="space-y-3">
        <div className="flex items-baseline justify-between gap-2">
          <h2 className="text-[14px] font-semibold text-[var(--sm-text)]">项目记忆</h2>
          <span className="text-[12px] text-[var(--sm-text-muted)]">共 {memories.length} 条</span>
        </div>

        {loadingMemories ? (
          <ListRowsSkeleton rows={3} />
        ) : memories.length === 0 ? (
          <SurfaceCard>
            <p className="py-6 text-center text-[12.5px] text-[var(--sm-text-muted)]">
              暂无项目记忆，可在右侧记录交接说明或关键架构决策。
            </p>
          </SurfaceCard>
        ) : (
          <div className="divide-y divide-[var(--sm-hairline)] rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)]">
            {memories.map((mem) => (
              <article key={mem.id} className="space-y-1.5 px-4 py-3.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
                      {mem.title}
                    </h3>
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      {MEMORY_KIND_LABELS[mem.kind]}
                    </span>
                    {!mem.confirmed ? <Badge tone="warn">待确认参考</Badge> : null}
                  </div>
                  <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                    {new Date(mem.createdAt).toLocaleString('zh-CN', {
                      month: '2-digit',
                      day: '2-digit',
                      hour: '2-digit',
                      minute: '2-digit',
                    })}
                  </span>
                </div>
                <p className="whitespace-pre-wrap break-words text-[13px] leading-[1.6] text-[var(--sm-text-muted)]">
                  {mem.content}
                </p>
              </article>
            ))}
          </div>
        )}
      </div>

      <SurfaceCard className="h-fit space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-[13.5px] font-semibold text-[var(--sm-text)]">记录新记忆</h2>
          <PopoverSelect
            ariaLabel="选择记忆类型"
            compact
            value={kind}
            options={CREATE_KIND_OPTIONS}
            onChange={(next) => setKind(next as 'handoff' | 'decision' | 'note')}
          />
        </div>

        <form noValidate onSubmit={handleSubmit} className="space-y-3">
          <input
            type="text"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="简短标题（可选）"
            className="h-9 w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 text-[13px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          <textarea
            rows={4}
            value={content}
            onChange={(event) => setContent(event.target.value)}
            placeholder="写下最新进展、下一步交接动作或技术决策…"
            className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[13px] leading-[1.6] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
          />
          <div className="flex justify-end">
            <Button
              variant="primary"
              size="sm"
              type="submit"
              disabled={!content.trim() || savingMemory}
            >
              {savingMemory ? '保存中…' : '写入项目记忆'}
            </Button>
          </div>
        </form>
      </SurfaceCard>
    </div>
  );
}
