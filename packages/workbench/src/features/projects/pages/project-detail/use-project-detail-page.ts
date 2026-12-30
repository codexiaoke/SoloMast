import { formatApiError, type ProjectStage } from '@solomast/api-client';
import { useState } from 'react';

import { mapApiProjectToRecord } from '../../../../core/project-adapter';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCreateProjectMemory,
  useProjectDetail,
  useProjectMemories,
  useUpdateProjectStage,
} from '../../api/use-project-detail';

export type ProjectDetailTab = 'handover' | 'tasks' | 'agents' | 'envs';

/** Orchestrates real PostgreSQL project detail, stage updates, and persisted project memories. */
export function useProjectDetailPage(projectId: string, initialTab: ProjectDetailTab = 'handover') {
  const { workspace } = useWorkspace();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTab] = useState<ProjectDetailTab>(initialTab);

  const detailQuery = useProjectDetail(workspace.id, projectId);
  const memoriesQuery = useProjectMemories(workspace.id, projectId);
  const createMemory = useCreateProjectMemory(workspace.id, projectId);
  const updateStage = useUpdateProjectStage(workspace.id, projectId);

  const apiProject = detailQuery.data;
  const memories = memoriesQuery.data ?? [];
  const project = apiProject ? mapApiProjectToRecord(apiProject, memories) : undefined;

  const handleAddMemory = (input: {
    kind: 'handoff' | 'decision' | 'note';
    title: string;
    content: string;
  }) => {
    createMemory.mutate(
      { ...input, confirmed: true },
      {
        onSuccess: () => showToast('已持久化至项目记忆并记入操作时间线'),
        onError: (err) => showToast(formatApiError(err, '写入项目记忆失败')),
      },
    );
  };

  const handleStageChange = (stage: ProjectStage) => {
    updateStage.mutate(stage, {
      onSuccess: () => showToast('已更新项目交付阶段并记入操作时间线'),
      onError: (err) => showToast(formatApiError(err, '更新项目阶段失败')),
    });
  };

  return {
    apiProject,
    project,
    loadingProject: detailQuery.isLoading,
    memories,
    loadingMemories: memoriesQuery.isLoading,
    savingMemory: createMemory.isPending,
    updatingStage: updateStage.isPending,
    tab,
    setTab,
    handleAddMemory,
    handleStageChange,
  };
}
