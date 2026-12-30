import type { IdeaResearchReport } from '@solomast/api-client';

import { AlertIcon, SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';
import type { IdeaViewItem } from '../../../api/use-ideas';

const STOP_REASON_LABELS: Record<IdeaResearchReport['stopReason'], string> = {
  completed: '完整完成',
  step_limit: '步数上限熔断（已保留阶段结论）',
  token_budget: 'Token 预算熔断（已保留阶段结论）',
  timeout: '超时熔断（已保留阶段结论）',
  canceled: '已取消',
};

export interface IdeaResearchSectionProps {
  idea: IdeaViewItem | undefined;
  reports: readonly IdeaResearchReport[];
  loadingReports: boolean;
  converting: boolean;
  reportIndex: number;
  onReportIndexChange: (index: number) => void;
  onOpenResearchDialog: () => void;
  onConvert: (ideaId: string) => void;
  onOpenProject: (projectId: string) => void;
  /** Hides redundant header title when embedded inside the mobile Drawer shell. */
  hideHeaderTitle?: boolean;
}

/** Real multi-version cited Markdown research reader and idempotent project conversion inspector. */
export function IdeaResearchSection({
  idea,
  reports,
  loadingReports,
  converting,
  reportIndex,
  onReportIndexChange,
  onOpenResearchDialog,
  onConvert,
  onOpenProject,
  hideHeaderTitle = false,
}: IdeaResearchSectionProps) {
  if (!idea) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条想法查看详情"
          description="可随时记录灵感、按需触发云端调研，并在确认可行后幂等转为正式项目。"
        />
      </div>
    );
  }

  const activeReport = reports[reportIndex] ?? reports[0];

  return (
    <div className="flex flex-col gap-5 p-5">
      <div className="space-y-3 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">{idea.id}</span>
          <Badge tone={reports.length > 0 ? 'ok' : 'accent'}>
            {reports.length > 0 ? `已沉淀 ${reports.length} 份报告` : idea.researchLabel}
          </Badge>
          <PropPill>{idea.category}</PropPill>
          {idea.tags.map((tag) => (
            <PropPill key={tag}>#{tag}</PropPill>
          ))}
        </div>

        {!hideHeaderTitle ? (
          <h2 className="text-[17px] font-semibold leading-[1.35] text-[var(--sm-text)]">
            {idea.title}
          </h2>
        ) : null}

        <p className="text-[13px] leading-[1.6] text-[var(--sm-text-muted)]">
          {idea.summary || '尚未补充背景说明。'}
        </p>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          {idea.convertedProjectId ? (
            <Button
              variant="primary"
              size="md"
              onClick={() => onOpenProject(idea.convertedProjectId ?? '')}
            >
              打开已立项项目 ({idea.convertedProjectId})
            </Button>
          ) : (
            <Button
              variant="primary"
              size="md"
              disabled={converting}
              onClick={() => onConvert(idea.id)}
            >
              {converting ? '正在幂等立项…' : '转为正式项目'}
            </Button>
          )}

          <Button
            variant="secondary"
            size="md"
            disabled={idea.researchStatus === 'running'}
            onClick={onOpenResearchDialog}
          >
            <SparkIcon size={13} />
            {idea.researchStatus === 'running'
              ? '云端调研运行中…'
              : reports.length > 0
                ? '发起新一轮调研'
                : '发起云端调研'}
          </Button>
        </div>
      </div>

      {loadingReports ? (
        <p className="py-6 text-center text-[12px] text-[var(--sm-text-muted)]">
          正在加载该想法的历史调研报告…
        </p>
      ) : reports.length > 0 && activeReport ? (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div
              className="flex flex-wrap items-center gap-1.5"
              role="tablist"
              aria-label="调研版本切换"
            >
              {reports.map((report, index) => {
                const selected = index === reportIndex;
                return (
                  <button
                    key={report.id}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => onReportIndexChange(index)}
                    className={cn(
                      'min-h-[26px] cursor-pointer rounded-[6px] border px-2.5 text-[12px] font-medium transition-colors',
                      selected
                        ? 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)]'
                        : 'border-transparent text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    v{reports.length - index} · {report.mode === 'comprehensive' ? '全面' : '专项'}
                  </button>
                );
              })}
            </div>
            <div className="flex items-center gap-2">
              <Badge tone={activeReport.stopReason === 'completed' ? 'ok' : 'warn'}>
                {STOP_REASON_LABELS[activeReport.stopReason]}
              </Badge>
              <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                {new Date(activeReport.createdAt).toLocaleString('zh-CN')}
              </span>
            </div>
          </div>

          <SurfaceCard className="space-y-3.5">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
                本次调研核心问题
              </p>
              <p className="mt-1 text-[13.5px] font-medium text-[var(--sm-text)]">
                {activeReport.question}
              </p>
              <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">{activeReport.summary}</p>
            </div>

            <div className="border-t border-[var(--sm-hairline)] pt-3">
              <p className="mb-2 text-[11.5px] font-semibold text-[var(--sm-text)]">
                调研正文（Markdown）
              </p>
              <pre className="whitespace-pre-wrap break-words rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3 font-sans text-[12.5px] leading-[1.65] text-[var(--sm-text)]">
                {activeReport.markdownBody}
              </pre>
            </div>

            {activeReport.sources.length > 0 ? (
              <div className="space-y-1.5 border-t border-[var(--sm-hairline)] pt-3">
                <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">
                  引用来源（{activeReport.sources.length} 条）
                </p>
                <ul className="space-y-1.5">
                  {activeReport.sources.map((src) => (
                    <li key={src.url} className="text-[11.5px] text-[var(--sm-text-muted)]">
                      <a
                        href={src.url}
                        target="_blank"
                        rel="noreferrer"
                        className="font-medium text-[var(--sm-tint-indigo-fg)] hover:underline"
                      >
                        {src.title || src.url}
                      </a>
                      {src.snippet ? <span className="ml-1.5">— {src.snippet}</span> : null}
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}

            {activeReport.openQuestions.length > 0 ? (
              <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3 py-2 text-[12px] text-[var(--sm-tint-amber-fg)]">
                <p className="inline-flex items-center gap-1.5 font-semibold">
                  <AlertIcon size={13} />
                  待确认边界与未决问题：
                </p>
                <ul className="mt-1 list-disc space-y-0.5 pl-4">
                  {activeReport.openQuestions.map((q) => (
                    <li key={q}>{q}</li>
                  ))}
                </ul>
              </div>
            ) : null}
          </SurfaceCard>
        </div>
      ) : (
        <EmptyState
          title={idea.researchStatus === 'running' ? '云端调研正在后台执行' : '尚未发起云端调研'}
          description={
            idea.researchStatus === 'running'
              ? '内置 Go Harness 正在后台执行只读调研，关闭浏览器不中断；完成后将通过 SSE 自动刷新报告。'
              : '想法池默认保持轻量，不会自动消耗模型额度；点击上方「发起云端调研」手动指定模型启动。'
          }
        />
      )}
    </div>
  );
}
