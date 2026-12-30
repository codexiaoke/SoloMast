import type { Project, ProjectMemory, ProjectStage } from '@solomast/api-client';

import type { AccentTone, ProjectRecord } from './workbench-store';

const TONES: readonly AccentTone[] = ['cyan', 'indigo', 'emerald', 'amber', 'coral'];

const STAGE_META: Record<
  ProjectStage,
  { label: string; group: 'active' | 'live'; tone: 'accent' | 'warn' | 'ok'; progress: number }
> = {
  discovery: { label: '探索立项', group: 'active', tone: 'accent', progress: 15 },
  planning: { label: '方案规划', group: 'active', tone: 'accent', progress: 30 },
  building: { label: '研发推进中', group: 'active', tone: 'accent', progress: 60 },
  testing: { label: '测试验收中', group: 'active', tone: 'warn', progress: 85 },
  launched: { label: '线上运行中', group: 'live', tone: 'ok', progress: 100 },
  paused: { label: '已暂停', group: 'active', tone: 'warn', progress: 50 },
  archived: { label: '已归档', group: 'live', tone: 'ok', progress: 100 },
};

/** Stage selector options aligned with backend ProjectStage enum. */
export const PROJECT_STAGE_OPTIONS: readonly { id: ProjectStage; label: string }[] = [
  { id: 'discovery', label: '探索立项' },
  { id: 'planning', label: '方案规划' },
  { id: 'building', label: '研发推进中' },
  { id: 'testing', label: '测试验收中' },
  { id: 'launched', label: '线上运行中' },
  { id: 'paused', label: '已暂停' },
  { id: 'archived', label: '已归档' },
];

function pickTone(seed: string): AccentTone {
  let hash = 0;
  for (let i = 0; i < seed.length; i++) {
    hash = (hash * 31 + seed.charCodeAt(i)) % 997;
  }
  return TONES[Math.abs(hash) % TONES.length] ?? 'indigo';
}

function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

/**
 * Adapts a persisted OpenAPI Project (and optional ProjectMemory rows) into the
 * workbench ProjectRecord view model so Sidebar, Overview, and Project Detail stay aligned.
 */
export function mapApiProjectToRecord(
  project: Project,
  memories: readonly ProjectMemory[] = [],
): ProjectRecord {
  const meta = STAGE_META[project.stage] ?? STAGE_META.discovery;
  const handoffs = memories.filter((m) => m.kind === 'handoff');
  const decisions = memories.filter((m) => m.kind === 'decision');
  const researchCount = memories.filter((m) => m.kind === 'research_report').length;
  const latestHandoff = handoffs[0];

  return {
    id: project.id,
    name: project.name,
    tone: pickTone(project.id),
    stage: meta.label,
    stageGroup: meta.group,
    stageTone: meta.tone,
    progress: meta.progress,
    doneTasks: 0,
    totalTasks: 0,
    goal: project.summary || '尚未填写项目目标说明。',
    agentName: '云端 Harness',
    agentDevice: project.slug,
    hostSummary: project.repoUrl ? project.repoUrl.replace(/^https?:\/\//, '') : project.slug,
    updatedAt: formatDateTime(project.updatedAt),
    repo: project.repoUrl || '尚未绑定 Git 仓库',
    branch: 'main',
    syncWarning: '',
    handover: {
      updatedBy: latestHandoff
        ? typeof latestHandoff.metadata.agentName === 'string'
          ? latestHandoff.metadata.agentName
          : '交接记录'
        : '项目档案',
      updatedAt: latestHandoff
        ? formatDateTime(latestHandoff.createdAt)
        : formatDateTime(project.updatedAt),
      goal: project.summary || '尚未填写阶段目标。',
      acceptanceItems:
        researchCount > 0 ? [`已随立项承接 ${researchCount} 份想法调研报告（待人工确认参考）`] : [],
      done: project.sourceIdeaId
        ? `由想法 ${project.sourceIdeaId} 幂等立项，当前处于「${meta.label}」阶段。`
        : `已登记至工作区，当前处于「${meta.label}」阶段。`,
      next: latestHandoff?.content ?? '暂无交接记录。',
      openIssues: '任务清单、外部 Agent 权限与部署环境将在后续版本逐步开放。',
    },
    decisions: decisions.map((d) => ({
      date: formatDateTime(d.createdAt),
      title: d.title,
      status: d.confirmed ? '已确认' : d.sourceType === 'agent' ? 'Agent 记录' : '待确认',
      reason: d.content,
    })),
    tasks: [],
    agents: [],
  };
}
