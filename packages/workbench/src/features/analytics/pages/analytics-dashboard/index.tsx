import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../shared/components/ui/popover-select';
import { SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useAnalyticsOverview, useProjectAnalyticsSummary } from '../../api/use-analytics';
import { AnalyticsSourceModal } from './dialogs/source-config-modal';
import { AnalyticsOverviewTable } from './sections/overview-table';
import { ProjectDetailPanel } from './sections/project-detail-panel';

type AnalyticsTab = 'overview' | 'detail';

/** Cross-project product telemetry overview and per-version health dashboard (PRD §2.5). */
export function AnalyticsDashboardPage() {
  const { workspace } = useWorkspace();
  const [days, setDays] = useState<'7' | '14' | '30'>('14');
  const [tab, setTab] = useState<AnalyticsTab>('overview');
  const [selectedProjectId, setSelectedProjectId] = useState('');
  const [configProjectId, setConfigProjectId] = useState('');

  const daysNum = Number.parseInt(days, 10);
  const overviewQ = useAnalyticsOverview(workspace.id, daysNum);
  const projects = overviewQ.data?.projects ?? [];

  const activeProjectId =
    projects.find((p) => p.projectId === selectedProjectId)?.projectId ??
    projects.find((p) => p.connected)?.projectId ??
    projects[0]?.projectId ??
    '';

  const summaryQ = useProjectAnalyticsSummary(
    workspace.id,
    tab === 'detail' ? activeProjectId : '',
    daysNum,
  );

  return (
    <PageShell
      title="运营数据"
      actions={
        <div className="flex items-center gap-2">
          <SegmentedControl<'7' | '14' | '30'>
            ariaLabel="统计周期"
            value={days}
            options={[
              { id: '7', label: '近 7 天' },
              { id: '14', label: '近 14 天' },
              { id: '30', label: '近 30 天' },
            ]}
            onChange={setDays}
          />
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              void overviewQ.refetch();
              if (tab === 'detail') void summaryQ.refetch();
            }}
          >
            刷新
          </Button>
        </div>
      }
    >
      {/* Single hairline summary strip */}
      <div className="flex flex-wrap items-center gap-3 border-b border-[var(--sm-hairline)] pb-3 text-[13px]">
        <span className="font-semibold text-[var(--sm-text)]">空间全盘活跃</span>
        <Badge tone="accent">DAU {overviewQ.data?.totalDau ?? 0}</Badge>
        <Badge tone="neutral">WAU {overviewQ.data?.totalWau ?? 0}</Badge>
        <span className="text-[12.5px] text-[var(--sm-text-muted)]">
          近 {daysNum} 天共 {(overviewQ.data?.totalEvents ?? 0).toLocaleString()} 事件 · 已接入{' '}
          {overviewQ.data?.connectedProjects ?? 0} / {overviewQ.data?.totalProjects ?? 0} 个项目
        </span>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <SegmentedControl<AnalyticsTab>
            ariaLabel="运营视图"
            value={tab}
            options={[
              { id: 'overview', label: '全盘项目概览', count: projects.length },
              { id: 'detail', label: '单项目版本与趋势' },
            ]}
            onChange={setTab}
          />
          {tab === 'detail' && projects.length > 0 ? (
            <PopoverSelect
              ariaLabel="选择分析项目"
              prefixLabel="项目"
              value={activeProjectId}
              options={projects.map((p) => ({
                id: p.projectId,
                label: p.connected ? p.projectName : `${p.projectName}（未接入）`,
              }))}
              onChange={setSelectedProjectId}
            />
          ) : null}
        </div>
        {tab === 'detail' && activeProjectId ? (
          <Button size="sm" variant="secondary" onClick={() => setConfigProjectId(activeProjectId)}>
            接入配置与密钥
          </Button>
        ) : null}
      </div>

      {tab === 'overview' ? (
        <AnalyticsOverviewTable
          rows={projects}
          onInspect={(pid) => {
            setSelectedProjectId(pid);
            setTab('detail');
          }}
          onConfigure={setConfigProjectId}
        />
      ) : (
        <ProjectDetailPanel
          summary={summaryQ.data}
          onConfigure={() => setConfigProjectId(activeProjectId)}
        />
      )}

      {configProjectId ? (
        <AnalyticsSourceModal
          open={Boolean(configProjectId)}
          workspaceId={workspace.id}
          projectId={configProjectId}
          onClose={() => setConfigProjectId('')}
        />
      ) : null}
    </PageShell>
  );
}
