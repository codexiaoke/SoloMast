import {
  type AgentPermissionMode,
  formatApiError,
  type ProjectStage,
  type UpdateProjectRequest,
  type WorkItem,
  type WorkItemPriority,
  type WorkItemStatus,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import {
  useDeleteAgentProjectGrant,
  useExternalAgents,
  useUpsertAgentProjectGrant,
} from '../../../../core/agents-api';
import { mapApiProjectToRecord } from '../../../../core/project-adapter';
import {
  useCreateWorkItem,
  useDeleteWorkItem,
  useUpdateWorkItem,
  useWorkItems,
} from '../../../../core/work-items-api';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useCreateProjectMemory,
  useProjectDetail,
  useProjectMemories,
  useProjectSources,
  useUpdateProject,
  useUpdateProjectStage,
} from '../../api/use-project-detail';

export type ProjectDetailTab = 'handover' | 'tasks' | 'agents' | 'envs';

/** Orchestrates real project detail, stage/info editing, persisted memories, sources, and project tasks. */
export function useProjectDetailPage(projectId: string, initialTab: ProjectDetailTab = 'handover') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [tab, setTab] = useState<ProjectDetailTab>(initialTab);
  const [editOpen, setEditOpen] = useState(false);

  const detailQuery = useProjectDetail(workspace.id, projectId);
  const memoriesQuery = useProjectMemories(workspace.id, projectId);
  const sourcesQuery = useProjectSources(workspace.id, projectId);
  const tasksQuery = useWorkItems(workspace.id, { projectId });
  const agentsQuery = useExternalAgents(workspace.id);

  const createMemory = useCreateProjectMemory(workspace.id, projectId);
  const updateStage = useUpdateProjectStage(workspace.id, projectId);
  const updateProject = useUpdateProject(workspace.id, projectId);
  const createTask = useCreateWorkItem(workspace.id);
  const updateTask = useUpdateWorkItem(workspace.id);
  const deleteTask = useDeleteWorkItem(workspace.id);
  const upsertGrant = useUpsertAgentProjectGrant(workspace.id);
  const deleteGrant = useDeleteAgentProjectGrant(workspace.id);

  const apiProject = detailQuery.data;
  const memories = memoriesQuery.data ?? [];
  const sources = sourcesQuery.data ?? [];
  const tasks = tasksQuery.data ?? [];
  const externalAgents = agentsQuery.data ?? [];
  const project = apiProject ? mapApiProjectToRecord(apiProject, memories) : undefined;

  const handleAddMemory = (input: {
    kind: 'handoff' | 'decision' | 'note';
    title: string;
    content: string;
  }) => {
    createMemory.mutate(
      { ...input, confirmed: true },
      {
        onSuccess: () => showToast('已保存到项目记忆'),
        onError: (err) => showToast(formatApiError(err, '写入项目记忆失败')),
      },
    );
  };

  const handleStageChange = (stage: ProjectStage) => {
    updateStage.mutate(stage, {
      onSuccess: () => showToast('已更新项目交付阶段'),
      onError: (err) => showToast(formatApiError(err, '更新项目阶段失败')),
    });
  };

  const handleUpdateProject = (body: UpdateProjectRequest) => {
    updateProject.mutate(body, {
      onSuccess: () => {
        setEditOpen(false);
        showToast('已保存项目修改');
      },
      onError: (err) => showToast(formatApiError(err, '更新项目信息失败')),
    });
  };

  const handleCreateTask = (input: {
    title: string;
    priority: WorkItemPriority;
    dueDate: string;
  }) => {
    createTask.mutate(
      {
        projectId,
        title: input.title,
        priority: input.priority,
        dueDate: input.dueDate || null,
        status: 'todo',
      },
      {
        onSuccess: () => showToast('已添加项目任务'),
        onError: (err) => showToast(formatApiError(err, '添加任务失败')),
      },
    );
  };

  const handleToggleTaskDone = (task: WorkItem) => {
    updateTask.mutate(
      { workItemId: task.id, body: { status: task.status === 'done' ? 'todo' : 'done' } },
      { onError: (err) => showToast(formatApiError(err, '更新任务状态失败')) },
    );
  };

  const handleChangeTaskStatus = (task: WorkItem, status: WorkItemStatus) => {
    updateTask.mutate(
      { workItemId: task.id, body: { status } },
      { onError: (err) => showToast(formatApiError(err, '更新任务状态失败')) },
    );
  };

  const handleChangeTaskPriority = (task: WorkItem, priority: WorkItemPriority) => {
    updateTask.mutate(
      { workItemId: task.id, body: { priority } },
      { onError: (err) => showToast(formatApiError(err, '更新优先级失败')) },
    );
  };

  const handleChangeTaskDueDate = (task: WorkItem, dueDate: string | null) => {
    updateTask.mutate(
      {
        workItemId: task.id,
        body: dueDate ? { dueDate } : { clearDueDate: true },
      },
      { onError: (err) => showToast(formatApiError(err, '更新截止日期失败')) },
    );
  };

  const handleDeleteTask = (task: WorkItem) => {
    deleteTask.mutate(task.id, {
      onSuccess: () => showToast(`已删除任务「${task.title}」`),
      onError: (err) => showToast(formatApiError(err, '删除任务失败')),
    });
  };

  const handleUpsertAgentGrant = (agentId: string, permissionMode: AgentPermissionMode) => {
    upsertGrant.mutate(
      { projectId, agentId, body: { permissionMode } },
      {
        onSuccess: () => showToast('已更新项目 Agent 权限'),
        onError: (err) => showToast(formatApiError(err, '更新项目权限失败')),
      },
    );
  };

  const handleRemoveAgentGrant = (agentId: string) => {
    deleteGrant.mutate(
      { projectId, agentId },
      {
        onSuccess: () => showToast('已撤回该 Agent 在本项目的权限'),
        onError: (err) => showToast(formatApiError(err, '撤回权限失败')),
      },
    );
  };

  const handleOpenAgentCenter = () => {
    void navigate({ to: '/agents', search: { tab: 'agents' } });
  };

  return {
    apiProject,
    project,
    loadingProject: detailQuery.isLoading,
    memories,
    loadingMemories: memoriesQuery.isLoading,
    savingMemory: createMemory.isPending,
    sources,
    tasks,
    loadingTasks: tasksQuery.isLoading,
    creatingTask: createTask.isPending,
    externalAgents,
    loadingAgents: agentsQuery.isLoading,
    savingAgentGrant: upsertGrant.isPending || deleteGrant.isPending,
    editOpen,
    setEditOpen,
    updatingProject: updateProject.isPending,
    tab,
    setTab,
    handleAddMemory,
    handleStageChange,
    handleUpdateProject,
    handleCreateTask,
    handleToggleTaskDone,
    handleChangeTaskStatus,
    handleChangeTaskPriority,
    handleChangeTaskDueDate,
    handleDeleteTask,
    handleUpsertAgentGrant,
    handleRemoveAgentGrant,
    handleOpenAgentCenter,
  };
}
