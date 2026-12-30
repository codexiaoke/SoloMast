import type { ProjectMemory, ProjectSourceSyncState } from '@solomast/api-client';
import { z } from 'zod';

export const views = [
  { id: 'handoff', label: '交接简报' },
  { id: 'decision', label: '决策记录' },
  { id: 'archive', label: '立项与调研' },
  { id: 'note', label: '项目笔记' },
] as const;
export type MemoryView = (typeof views)[number]['id'];
export type MemorySearch = { view?: MemoryView; record?: string };

export const outcomes = [
  { id: 'adopted', label: '已采用', tone: 'ok' },
  { id: 'rejected', label: '已否决', tone: 'error' },
  { id: 'deferred', label: '暂缓', tone: 'warn' },
] as const;

export const syncLabels: Record<ProjectSourceSyncState, string> = {
  clean: '工作区干净',
  dirty: '有未提交改动',
  ahead: '有未推送提交',
  behind: '落后于远程',
  unknown: '同步状态未知',
};

export const briefFields = [
  { key: 'summary', label: '已完成' },
  { key: 'next', label: '下一步' },
  { key: 'questions', label: '未决事项' },
  { key: 'acceptance', label: '验收条件' },
  { key: 'artifacts', label: '相关成果' },
] as const;

const syncState = z.enum(['clean', 'dirty', 'ahead', 'behind', 'unknown']);
const briefSchema = z.object({
  summary: z.string(),
  next: z.string().default(''),
  questions: z.string().default(''),
  acceptance: z.string().default(''),
  artifacts: z.string().default(''),
  deviceLabel: z.string().default(''),
  branch: z.string().default(''),
  syncState: syncState.catch('unknown'),
});
export type Brief = z.infer<typeof briefSchema>;

export function fromAgent(row: ProjectMemory) {
  return (
    row.sourceType === 'agent' ||
    row.sourceType === 'agent_report' ||
    (row.kind === 'handoff' &&
      row.sourceId === row.createdBy &&
      Boolean(row.metadata.agentId && row.metadata.reportId))
  );
}

export function readBrief(row: ProjectMemory): Brief {
  const parsed = briefSchema.safeParse(row.metadata);
  if (parsed.success) return parsed.data;
  // Earlier MCP reports embedded branch and continuation details in the body.
  if (fromAgent(row)) {
    const [body, ...next] = row.content.split('\n\nNext steps:\n');
    const match = body?.match(/\n\nBranch: (.+) \(sync: (\w+)\)$/);
    return briefSchema.parse({
      summary: body?.slice(0, match?.index) ?? '',
      next: next.join('\n\nNext steps:\n'),
      branch: match?.[1],
      syncState: match?.[2],
    });
  }
  return briefSchema.parse({ summary: row.content });
}

export function memoryTitle(row: ProjectMemory) {
  if (row.kind === 'idea_origin') return row.title.replace(/^Originating Idea: /, '');
  if (row.kind === 'research_report') return row.title.replace(/^Research Report: /, '');
  if (row.kind === 'handoff' && fromAgent(row) && /^\[.+\] Handover$/.test(row.title))
    return 'Agent 交接';
  return row.title;
}

export function memoryAuthor(row: ProjectMemory, userId?: string) {
  const name = row.metadata.agentName;
  if (fromAgent(row) && typeof name === 'string' && name) return name;
  if (fromAgent(row)) return row.title.match(/^\[(.+)\] Handover$/)?.[1] ?? 'Agent';
  if (row.kind === 'idea_origin') return '原始想法';
  if (row.kind === 'research_report') return '调研报告';
  return row.createdBy === userId ? '我' : row.createdBy;
}

export function memoryDate(iso: string) {
  return new Date(iso).toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  });
}

export function memoryPreview(row: ProjectMemory) {
  if (row.kind === 'handoff') {
    const brief = readBrief(row);
    return brief.next ? `下一步 · ${brief.next}` : brief.summary || row.content;
  }
  if (
    row.kind === 'research_report' &&
    typeof row.metadata.summary === 'string' &&
    row.metadata.summary
  )
    return row.metadata.summary;
  if (row.kind === 'decision' && row.confirmed && row.metadata.outcome)
    return row.content.replace(/^结论：[^\n]+\n\n/, '');
  return row.content;
}

export function filterMemories(
  rows: readonly ProjectMemory[],
  view: MemoryView,
  term: string,
  userId?: string,
) {
  const q = term.trim().toLowerCase();
  return rows.filter((row) => {
    if (q)
      return [
        row.title,
        row.content,
        memoryAuthor(row, userId),
        outcomes.find((o) => o.id === row.metadata.outcome)?.label,
        row.metadata.summary,
        row.metadata.deviceLabel,
        row.metadata.branch,
      ].some((v) => typeof v === 'string' && v.toLowerCase().includes(q));
    return view === 'archive'
      ? row.kind === 'idea_origin' || row.kind === 'research_report'
      : row.kind === view;
  });
}
