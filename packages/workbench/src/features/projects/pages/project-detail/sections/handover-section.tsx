import type { ProjectMemory } from '@solomast/api-client';
import { useState } from 'react';

import type { ProjectRecord } from '../../../../../core/workbench-store';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const MEMORY_KIND_LABELS: Record<ProjectMemory['kind'], string> = {
  idea_origin: '想法立项来源',
  research_report: '想法调研报告',
  decision: '架构决策 (ADR)',
  handoff: '跨设备交接',
  note: '项目笔记',
};

const CREATE_KIND_OPTIONS = [
  { id: 'handoff', label: '下一步交接说明' },
  { id: 'decision', label: '关键架构决策 (ADR)' },
  { id: 'note', label: '项目备忘笔记' },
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

/** Real PostgreSQL-backed project handover & memory ledger (idea origin, research carry-over, ADRs). */
export function HandoverSection({
  project,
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
      (kind === 'handoff' ? '最新交接说明' : kind === 'decision' ? '架构决策记录' : '项目笔记');
    onAddMemory({ kind, title: cleanedTitle, content: cleanedContent });
    setTitle('');
    setContent('');
  };

  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1.4fr)_minmax(0,0.95fr)]">
      <div className="space-y-4">
        <SurfaceCard className="space-y-3.5">
          <SectionHeader
            title="项目交接与持久化记忆"
            subtitle={`最近更新：${project.updatedAt} · 共 ${memories.length} 条记录`}
            badge={<Badge tone="ok">已接真实 PostgreSQL</Badge>}
          />

          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
            <p className="text-[11px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
              当前目标与概览
            </p>
            <p className="mt-1 text-[13px] leading-[1.6] text-[var(--sm-text)]">{project.goal}</p>
          </div>

          <form
            noValidate
            onSubmit={handleSubmit}
            className="space-y-2.5 border-t border-[var(--sm-hairline)] pt-3"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[12px] font-semibold text-[var(--sm-text)]">
                追加交接说明 / 架构决策
              </span>
              <PopoverSelect
                ariaLabel="选择记忆类型"
                compact
                value={kind}
                options={CREATE_KIND_OPTIONS}
                onChange={(next) => setKind(next as 'handoff' | 'decision' | 'note')}
              />
            </div>
            <input
              type="text"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              placeholder="简短标题（可选，如：数据库迁移锁定规则）"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-1.5 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
            <textarea
              rows={3}
              value={content}
              onChange={(event) => setContent(event.target.value)}
              placeholder="记录最新进展、下一步交接动作或不可推翻的技术决策…"
              className="w-full rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] leading-[1.55] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)]"
            />
            <div className="flex justify-end">
              <Button
                variant="primary"
                size="sm"
                type="submit"
                disabled={!content.trim() || savingMemory}
              >
                {savingMemory ? '正在持久化…' : '写入项目记忆'}
              </Button>
            </div>
          </form>
        </SurfaceCard>
      </div>

      <SurfaceCard className="h-fit space-y-3">
        <SectionHeader
          title="历史记忆时间线（来源 + 调研 + ADR）"
          subtitle="想法转项目时自动带入的调研报告默认标为「待确认参考」"
        />
        {loadingMemories ? (
          <p className="py-4 text-center text-[12px] text-[var(--sm-text-muted)]">
            正在加载项目记忆…
          </p>
        ) : memories.length === 0 ? (
          <p className="py-4 text-center text-[12px] text-[var(--sm-text-muted)]">
            暂无项目记忆记录，可在左侧追加第一条交接说明或架构决策。
          </p>
        ) : (
          <ul className="space-y-3">
            {memories.map((mem) => (
              <li
                key={mem.id}
                className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <PropPill>{MEMORY_KIND_LABELS[mem.kind]}</PropPill>
                    <Badge tone={mem.confirmed ? 'ok' : 'warn'}>
                      {mem.confirmed ? '已确认' : '待确认参考'}
                    </Badge>
                  </div>
                  <span className="sm-mono text-[10.5px] text-[var(--sm-text-muted)]">
                    {new Date(mem.createdAt).toLocaleString('zh-CN')}
                  </span>
                </div>
                <p className="mt-2 text-[12.5px] font-semibold text-[var(--sm-text)]">
                  {mem.title}
                </p>
                <p className="mt-1 whitespace-pre-wrap break-words text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
                  {mem.content}
                </p>
              </li>
            ))}
          </ul>
        )}
      </SurfaceCard>
    </div>
  );
}
