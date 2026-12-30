import { PROJECT_MODULES_META, type ProjectModuleKey } from '../../../../core/project-space-types';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Badge, StatusDot } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { DetailPanelSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../shared/components/ui/surface-card';
import { EditProjectDialog } from './dialogs/edit-project-dialog';
import type { MemorySearch } from './project-memory';
import { HandoverSection } from './sections/handover-section';
import { ModulePreviewSection } from './sections/module-preview-section';
import { OverviewSection } from './sections/overview-section';
import { ProjectAgentsSection } from './sections/project-agents-section';
import { ProjectSettingsSection } from './sections/project-settings-section';
import { SourcesSection } from './sections/sources-section';
import { TasksSection } from './sections/tasks-section';
import { useProjectDetailPage } from './use-project-detail-page';

export interface ProjectDetailPageProps {
  projectId: string;
  initialTab?: ProjectModuleKey;
  search?: MemorySearch & { item?: string; agentView?: 'access' | 'deliveries' };
}

export function ProjectDetailPage({ projectId, initialTab, search }: ProjectDetailPageProps) {
  const state = useProjectDetailPage(projectId, initialTab);

  if (state.loadingProject) {
    return (
      <PageShell title="项目详情">
        <DetailPanelSkeleton />
      </PageShell>
    );
  }

  if (!state.project || !state.apiProject) {
    return (
      <PageShell title="未找到项目">
        <EmptyState title="项目不存在" description="请从「全部项目」或左侧栏选择有效项目。" />
      </PageShell>
    );
  }

  const { project, apiProject, spaceConfig } = state;
  const openEdit = () => state.setEditOpen(true);
  const editDialog = (
    <EditProjectDialog
      open={state.editOpen}
      project={apiProject}
      submitting={state.updatingProject}
      onClose={() => state.setEditOpen(false)}
      onSubmit={state.handleUpdateProject}
    />
  );
  if (state.tab === 'overview') {
    return (
      <>
        <OverviewSection
          project={project}
          apiProject={apiProject}
          goal={project.goal}
          config={spaceConfig}
          memories={state.memories}
          sources={state.sources}
          authorizedAgents={state.authorizedAgents}
          onOpenEdit={openEdit}
          onNavigateTab={state.navigateTab}
        />
        {editDialog}
      </>
    );
  }
  if (state.tab === 'work_items') {
    const props = { project: apiProject, agents: state.externalAgents };
    return <TasksSection key={projectId} selectedId={search?.item} {...props} />;
  }
  if (state.tab === 'memory') {
    const props = {
      project: apiProject,
      query: state.memoriesQuery,
      agents: state.authorizedAgents,
    };
    return <HandoverSection key={projectId} {...props} search={search} />;
  }
  if (state.tab === 'agents') {
    return (
      <ProjectAgentsSection
        key={apiProject.workspaceId + projectId}
        projectId={projectId}
        projectName={apiProject.name}
        query={state.agentsQuery}
        view={search?.agentView}
      />
    );
  }

  const activeMeta = PROJECT_MODULES_META.find((m) => m.key === state.tab);

  return (
    <PageShell
      title={activeMeta?.label ?? project.name}
      description={activeMeta?.shortDesc}
      actions={
        <>
          <Badge tone={project.stageTone}>
            <StatusDot tone={project.stageTone} pulse={apiProject.stage === 'launched'} />
            {project.stage}
          </Badge>
          <Button variant="secondary" size="sm" onClick={openEdit}>
            编辑信息
          </Button>
        </>
      }
    >
      {state.tab === 'sources' ? (
        <SourcesSection
          apiSources={state.sources}
          localSources={spaceConfig.localSources}
          repoUrl={apiProject.repoUrl}
          onAddSource={state.handleAddLocalSource}
          onUpdateSync={state.handleUpdateLocalSourceSync}
          onRemoveSource={state.handleRemoveLocalSource}
          onOpenImportWizard={state.handleOpenImportWizard}
        />
      ) : state.tab === 'settings' ? (
        <ProjectSettingsSection
          apiProject={apiProject}
          config={spaceConfig}
          savingProject={state.updatingProject}
          onSaveProject={state.handleUpdateProject}
          onUpdateConfig={state.handleUpdateSpaceMeta}
          onToggleModule={state.handleToggleModule}
          onApplyPreset={state.handleApplyModulePreset}
          onArchiveProject={() => state.handleStageChange('archived')}
        />
      ) : state.tab === 'feedback' ? (
        <ModulePreviewSection
          onBackToOverview={() => state.navigateTab('overview')}
          onOpenSettings={() => state.navigateTab('settings')}
        />
      ) : null}

      {editDialog}
    </PageShell>
  );
}
