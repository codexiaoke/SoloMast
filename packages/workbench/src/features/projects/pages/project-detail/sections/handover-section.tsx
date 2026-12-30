import { useState } from 'react';

import type { ProjectRecord } from '../../../../../core/workbench-store';
import { AlertIcon, CheckCircleIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface HandoverSectionProps {
  project: ProjectRecord;
  onSaveNote: (note: string) => void;
  onOpenApproval: (approvalId: string) => void;
}

/** Editorial project handover canvas surfacing latest context, decisions, and quick note entry. */
export function HandoverSection({ project, onSaveNote, onOpenApproval }: HandoverSectionProps) {
  const [draftNote, setDraftNote] = useState('');

  const handleSubmit = (event: React.FormEvent) => {
    event.preventDefault();
    const cleaned = draftNote.trim();
    if (!cleaned) return;
    onSaveNote(cleaned);
    setDraftNote('');
  };

  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,1.45fr)_minmax(0,0.9fr)]">
      <div className="space-y-4">
        {project.syncWarning ? (
          <div className="flex items-start gap-2.5 rounded-[var(--sm-radius-lg)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3.5 py-2.5 text-[12px] leading-[1.5] text-[var(--sm-tint-amber-fg)]">
            <AlertIcon size={15} className="mt-0.5 shrink-0" />
            <span>{project.syncWarning}</span>
          </div>
        ) : null}

        <SurfaceCard className="space-y-4">
          <SectionHeader
            title="最新接手摘要"
            subtitle={`最近交接：${project.handover.updatedBy} · ${project.handover.updatedAt}`}
            badge={<Badge tone="accent">跨设备统一记忆</Badge>}
          />

          <div className="space-y-3 border-t border-[var(--sm-hairline)] pt-3">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
                当前阶段目标
              </p>
              <p className="mt-1 text-[13.5px] leading-[1.6] text-[var(--sm-text)]">
                {project.handover.goal}
              </p>
            </div>

            <div>
              <p className="text-[11px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
                验收标准
              </p>
              <ul className="mt-1.5 space-y-1.5">
                {project.handover.acceptanceItems.map((item) => (
                  <li
                    key={item}
                    className="flex items-start gap-2 text-[12.5px] leading-[1.5] text-[var(--sm-text)]"
                  >
                    <CheckCircleIcon
                      size={14}
                      className="mt-0.5 shrink-0 text-[var(--sm-tint-emerald-fg)]"
                    />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
            </div>

            <div className="grid grid-cols-1 gap-3 border-t border-[var(--sm-hairline)] pt-3 md:grid-cols-2">
              <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3">
                <p className="text-[11px] font-semibold text-[var(--sm-text-muted)]">已完成</p>
                <p className="mt-1 text-[12.5px] leading-[1.55] text-[var(--sm-text)]">
                  {project.handover.done}
                </p>
              </div>
              <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-indigo-border)] bg-[var(--sm-bg-well)] p-3">
                <p className="text-[11px] font-semibold text-[var(--sm-tint-indigo-fg)]">
                  下一步行动
                </p>
                <p className="mt-1 text-[12.5px] leading-[1.55] text-[var(--sm-text)]">
                  {project.handover.next}
                  {project.handover.nextRefId ? (
                    <>
                      {' '}
                      <button
                        type="button"
                        onClick={() => onOpenApproval(project.handover.nextRefId ?? '')}
                        className="sm-mono inline-flex min-h-[24px] cursor-pointer items-center rounded bg-[var(--sm-tint-indigo-bg)] px-1.5 text-[11.5px] font-semibold text-[var(--sm-tint-indigo-fg)] hover:underline"
                      >
                        {project.handover.nextRefId}
                      </button>
                    </>
                  ) : null}
                  {project.handover.nextTail ?? ''}
                </p>
              </div>
            </div>

            <div className="text-[12px] text-[var(--sm-text-muted)]">
              <strong className="font-semibold text-[var(--sm-text)]">待确认问题：</strong>
              {project.handover.openIssues}
            </div>
          </div>
        </SurfaceCard>

        <SurfaceCard>
          <form noValidate onSubmit={handleSubmit} className="space-y-2.5">
            <label
              htmlFor="handover-note"
              className="block text-[12px] font-semibold text-[var(--sm-text)]"
            >
              追加下一步交接说明
            </label>
            <div className="flex flex-col gap-2 sm:flex-row">
              <input
                id="handover-note"
                type="text"
                value={draftNote}
                onChange={(event) => setDraftNote(event.target.value)}
                placeholder="例如：合并 release/v1.4.2 后重点观察死信重放接口耗时…"
                className="flex-1 rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-3 py-2 text-[12.5px] text-[var(--sm-text)] placeholder:text-[var(--sm-text-muted)] focus:border-[var(--sm-focus-ring)]"
              />
              <Button variant="primary" type="submit" disabled={!draftNote.trim()}>
                更新交接点
              </Button>
            </div>
          </form>
        </SurfaceCard>
      </div>

      <SurfaceCard className="h-fit space-y-3">
        <SectionHeader
          title="关键架构决策（ADR）"
          subtitle="防止隔周回来或切换 Agent 时重复推翻已确认方案"
        />
        {project.decisions.length === 0 ? (
          <p className="py-4 text-[12px] text-[var(--sm-text-muted)]">暂无记录的架构决策。</p>
        ) : (
          <ul className="space-y-3">
            {project.decisions.map((decision) => (
              <li
                key={decision.title}
                className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <Badge tone="ok">{decision.status}</Badge>
                  <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                    {decision.date}
                  </span>
                </div>
                <p className="mt-2 text-[12.5px] font-semibold leading-[1.45] text-[var(--sm-text)]">
                  {decision.title}
                </p>
                <p className="mt-1 text-[12px] leading-[1.5] text-[var(--sm-text-muted)]">
                  {decision.reason}
                </p>
              </li>
            ))}
          </ul>
        )}
      </SurfaceCard>
    </div>
  );
}
