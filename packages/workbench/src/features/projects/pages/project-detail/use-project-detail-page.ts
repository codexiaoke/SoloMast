import { formatApiError, type ProjectStage, type UpdateProjectRequest } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { hasProjectGrant } from '../../../../core/agent-permissions';
import { useProjectAgentActivity } from '../../../../core/agents-api';
import { mapApiProjectToRecord } from '../../../../core/project-adapter';
import { useProjectSpaceConfig, useProjectSpaceStore } from '../../../../core/project-space-store';
import {
  buildProjectModulePath,
  type LocalProjectSource,
  type LocalSourceSyncState,
  type ProjectModuleKey,
} from '../../../../core/project-space-types';
import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  useProjectDetail,
  useProjectMemories,
  useProjectSources,
  useUpdateProject,
  useUpdateProjectStage,
} from '../../api/use-project-detail';

export type ProjectDetailTab = ProjectModuleKey;

/** Orchestrates real project APIs together with local prototype state for all project-space modules. */
export function useProjectDetailPage(projectId: string, activeTab: ProjectModuleKey = 'overview') {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [editOpen, setEditOpen] = useState(false);

  const spaceConfig = useProjectSpaceConfig(projectId);
  const toggleModule = useProjectSpaceStore((s) => s.toggleModule);
  const applyModulePreset = useProjectSpaceStore((s) => s.applyModulePreset);
  const updateOverviewMeta = useProjectSpaceStore((s) => s.updateOverviewMeta);
  const addLocalSource = useProjectSpaceStore((s) => s.addLocalSource);
  const updateLocalSourceSync = useProjectSpaceStore((s) => s.updateLocalSourceSync);
  const removeLocalSource = useProjectSpaceStore((s) => s.removeLocalSource);

  const detailQuery = useProjectDetail(workspace.id, projectId);
  const memoriesQuery = useProjectMemories(workspace.id, projectId);
  const sourcesQuery = useProjectSources(workspace.id, projectId);
  const needsAgents =
    activeTab === 'agents' ||
    activeTab === 'memory' ||
    activeTab === 'work_items' ||
    activeTab === 'overview';
  const agentsQuery = useProjectAgentActivity(workspace.id, needsAgents ? projectId : '');

  const updateStage = useUpdateProjectStage(workspace.id, projectId);
  const updateProject = useUpdateProject(workspace.id, projectId);

  const apiProject = detailQuery.data;
  const memories = memoriesQuery.data ?? [];
  const sources = sourcesQuery.data ?? [];
  const externalAgents = agentsQuery.data?.agents ?? [];
  const project = apiProject ? mapApiProjectToRecord(apiProject, memories) : undefined;
  const authorizedAgents = externalAgents.filter((a) => hasProjectGrant(a, projectId));

  const navigateTab = (nextTab: ProjectModuleKey) => {
    void navigate({ to: buildProjectModulePath(projectId, nextTab) });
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

  return {
    apiProject,
    project,
    spaceConfig,
    loadingProject: detailQuery.isLoading,
    memories,
    memoriesQuery,
    sources,
    externalAgents,
    authorizedAgents,
    agentsQuery,
    editOpen,
    setEditOpen,
    updatingProject: updateProject.isPending,
    tab: activeTab,
    navigateTab,
    handleStageChange,
    handleUpdateProject,
    handleOpenImportWizard: () => void navigate({ to: '/projects/import' }),
    handleUpdateSpaceMeta: (patch: { tags?: string[] }) => {
      updateOverviewMeta(projectId, patch);
    },
    handleAddLocalSource: (input: Omit<LocalProjectSource, 'id' | 'updatedAt'>) => {
      addLocalSource(projectId, input);
      showToast(`已关联来源「${input.label}」`);
    },
    handleUpdateLocalSourceSync: (sourceId: string, syncState: LocalSourceSyncState) => {
      updateLocalSourceSync(projectId, sourceId, syncState);
      showToast('已更新来源同步状态');
    },
    handleRemoveLocalSource: (sourceId: string) => {
      removeLocalSource(projectId, sourceId);
      showToast('已移除该来源');
    },
    handleToggleModule: (key: ProjectModuleKey) => {
      toggleModule(projectId, key);
      showToast('已更新左侧项目导航模块');
    },
    handleApplyModulePreset: (preset: 'standard' | 'minimal') => {
      applyModulePreset(projectId, preset);
      showToast(preset === 'minimal' ? '已切换为极简小项目模式' : '已恢复推荐全栈默认模块');
    },
  };
}
