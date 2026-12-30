import {
  convertIdeaToProject,
  createIdea,
  type Idea,
  type ResearchMode,
  startIdeaResearch,
  updateIdea,
} from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useApiClient } from '../../../core/api-context';
import {
  ideaReportsQueryOptions,
  ideaResearchModelsQueryOptions,
  ideasListQueryOptions,
} from './ideas.queries';
import { ideasKeys } from './query-keys';

export interface CreateIdeaInput {
  title: string;
  category: string;
  tags: string[];
  summary: string;
}

export interface StartResearchFormInput {
  ideaId: string;
  modelId: string;
  mode: ResearchMode;
  question: string;
  topic?: string;
}

export interface IdeaViewItem {
  id: string;
  title: string;
  category: string;
  tags: string[];
  starred: boolean;
  status: Idea['status'];
  researchStatus: 'running' | 'converted' | 'archived' | 'active';
  researchLabel: string;
  updatedAt: string;
  convertedProjectId: string | null;
  summary: string;
}

function formatShortTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function toIdeaViewItem(idea: Idea, runningSet: Set<string>): IdeaViewItem {
  const isRunning = runningSet.has(idea.id);
  let researchStatus: IdeaViewItem['researchStatus'] = 'active';
  let researchLabel = '待评估 · 可按需调研';
  if (isRunning) {
    researchStatus = 'running';
    researchLabel = '云端调研运行中';
  } else if (idea.status === 'converted' || idea.projectId) {
    researchStatus = 'converted';
    researchLabel = `已转项目 → ${idea.projectId ?? ''}`;
  } else if (idea.status === 'archived' || idea.status === 'shelved') {
    researchStatus = 'archived';
    researchLabel = idea.status === 'shelved' ? '已搁置' : '已归档';
  }

  return {
    id: idea.id,
    title: idea.title,
    category: idea.category || '未分类',
    tags: idea.tags,
    starred: idea.starred,
    status: idea.status,
    researchStatus,
    researchLabel,
    updatedAt: formatShortTime(idea.updatedAt),
    convertedProjectId: idea.projectId ?? null,
    summary: idea.summary,
  };
}

/** Reads workspace-scoped real ideas from PostgreSQL and decorates active research runs. */
export function useIdeasList(workspaceId: string) {
  const client = useApiClient();
  return useQuery({
    ...ideasListQueryOptions(client, workspaceId),
    select: (data): IdeaViewItem[] => {
      const runningSet = new Set(data.runningIdeaIds);
      return data.ideas.map((idea) => toIdeaViewItem(idea, runningSet));
    },
  });
}

/** Reads persisted cited Markdown research reports attached to a single idea. */
export function useIdeaResearchReports(workspaceId: string, ideaId: string) {
  const client = useApiClient();
  return useQuery(ideaReportsQueryOptions(client, workspaceId, ideaId));
}

/** Reads enabled AI models selectable when triggering background cloud research. */
export function useIdeaResearchModels(workspaceId: string) {
  const client = useApiClient();
  return useQuery(ideaResearchModelsQueryOptions(client, workspaceId));
}

/** Persists a newly captured idea record via POST /api/v1/workspaces/{workspaceId}/ideas. */
export function useCreateIdea(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: CreateIdeaInput) =>
      createIdea({
        client,
        path: { workspaceId },
        body: {
          title: input.title,
          category: input.category,
          tags: input.tags,
          summary: input.summary,
        },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ideasKeys.all(workspaceId) });
      // Cross-module invalidation updates Operation Timeline and Shell command palette.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
    },
  });
}

/** Toggles starred priority on a persisted idea record. */
export function useToggleIdeaStar(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ ideaId, nextStarred }: { ideaId: string; nextStarred: boolean }) =>
      updateIdea({
        client,
        path: { workspaceId, ideaId },
        body: { starred: nextStarred },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ideasKeys.list(workspaceId) });
    },
  });
}

/** Enqueues a durable River background research task bound strictly to ideaId and modelId. */
export function useTriggerIdeaResearch(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: StartResearchFormInput) =>
      startIdeaResearch({
        client,
        path: { workspaceId, ideaId: input.ideaId },
        body: {
          modelId: input.modelId,
          mode: input.mode,
          topic: input.topic,
          question: input.question,
        },
      }),
    onSuccess: (_res, vars) => {
      void queryClient.invalidateQueries({ queryKey: ideasKeys.list(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: ideasKeys.reports(workspaceId, vars.ideaId) });
      // Cross-module invalidation refreshes Operations background tasks and Cloud Harness sessions.
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'operations'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'agents'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
    },
  });
}

/** Idempotently converts an idea into a formal project, carrying over research reports as project memory. */
export function useConvertIdeaToProject(workspaceId: string) {
  const client = useApiClient();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (ideaId: string) =>
      convertIdeaToProject({
        client,
        path: { workspaceId, ideaId },
        body: {},
      }),
    onSuccess: () => {
      // Cross-module invalidation refreshes Sidebar project list, Projects page, Timeline, and Idea Pool.
      void queryClient.invalidateQueries({ queryKey: ideasKeys.all(workspaceId) });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'projects'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'timeline'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'shell'] });
      void queryClient.invalidateQueries({ queryKey: [workspaceId, 'overview'] });
    },
  });
}
