import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { CreateIdeaDialog } from './dialogs/create-idea-dialog';
import { StartResearchDialog } from './dialogs/start-research-dialog';
import { IdeaListSection } from './sections/idea-list-section';
import { IdeaResearchSection } from './sections/idea-research-section';
import { useIdeaPoolPage } from './use-idea-pool-page';

export interface IdeaPoolPageProps {
  initialIdeaId?: string;
}

/** Persistent split workbench for capturing real ideas, running River research, and converting to projects. */
export function IdeaPoolPage({ initialIdeaId }: IdeaPoolPageProps) {
  const state = useIdeaPoolPage(initialIdeaId);

  return (
    <>
      <SplitWorkbench
        subbar={
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <h1 className="text-[14.5px] font-semibold text-[var(--sm-text)]">想法池</h1>
              <Badge tone="neutral">{state.allIdeas.length} 条记录</Badge>
              <span className="hidden text-[12px] text-[var(--sm-text-muted)] sm:inline">
                轻量记录灵感 · 按需云端调研 · 一键幂等立项
              </span>
            </div>
            <Button variant="primary" size="sm" onClick={() => state.setCreateOpen(true)}>
              + 记录新想法
            </Button>
          </div>
        }
        master={
          <IdeaListSection
            allIdeas={state.allIdeas}
            ideas={state.filteredIdeas}
            loading={state.loadingIdeas}
            selectedId={state.selectedIdea?.id}
            filter={state.filter}
            query={state.query}
            onFilterChange={state.setFilter}
            onQueryChange={state.setQuery}
            onSelect={(id) => state.selectIdea(id, window.innerWidth < 768)}
            onToggleStar={state.handleToggleStar}
          />
        }
        detail={
          <IdeaResearchSection
            idea={state.selectedIdea}
            reports={state.reports}
            loadingReports={state.loadingReports}
            converting={state.converting}
            reportIndex={state.reportIndex}
            onReportIndexChange={state.setReportIndex}
            onOpenResearchDialog={() => state.setResearchOpen(true)}
            onConvert={state.handleConvert}
            onOpenProject={state.openLinkedProject}
          />
        }
      />

      <Drawer
        open={state.mobileDetailOpen && Boolean(state.selectedIdea)}
        onClose={() => state.setMobileDetailOpen(false)}
        title={state.selectedIdea?.title ?? '想法详情'}
        subtitle={state.selectedIdea?.researchLabel}
      >
        <div className="-mx-4 -my-4">
          <IdeaResearchSection
            idea={state.selectedIdea}
            reports={state.reports}
            loadingReports={state.loadingReports}
            converting={state.converting}
            reportIndex={state.reportIndex}
            onReportIndexChange={state.setReportIndex}
            onOpenResearchDialog={() => state.setResearchOpen(true)}
            onConvert={state.handleConvert}
            onOpenProject={(projectId) => {
              state.setMobileDetailOpen(false);
              state.openLinkedProject(projectId);
            }}
            hideHeaderTitle
          />
        </div>
      </Drawer>

      <CreateIdeaDialog
        open={state.createOpen}
        submitting={state.creatingIdea}
        existingCategories={state.existingCategories}
        existingTags={state.existingTags}
        onClose={() => state.setCreateOpen(false)}
        onSubmit={state.handleCreate}
      />

      <StartResearchDialog
        open={state.researchOpen}
        idea={state.selectedIdea}
        models={state.models}
        submitting={state.startingResearch}
        onClose={() => state.setResearchOpen(false)}
        onOpenModelsPage={state.openModelsPage}
        onSubmit={state.handleStartResearch}
      />
    </>
  );
}
