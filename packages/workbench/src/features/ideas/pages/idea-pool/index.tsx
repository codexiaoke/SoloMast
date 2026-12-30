import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { CreateIdeaDialog } from './dialogs/create-idea-dialog';
import { EditIdeaDialog } from './dialogs/edit-idea-dialog';
import { ManageCategoriesDialog } from './dialogs/manage-categories-dialog';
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
            <div className="flex items-baseline gap-2">
              <h1 className="text-[15px] font-semibold text-[var(--sm-text)]">想法池</h1>
              <span className="sm-mono text-[12px] text-[var(--sm-text-muted)]">
                {state.allIdeas.length}
              </span>
            </div>
            <div className="flex items-center gap-2">
              <Button variant="secondary" size="sm" onClick={() => state.setCategoriesOpen(true)}>
                管理分类
              </Button>
              <Button variant="primary" size="sm" onClick={() => state.setCreateOpen(true)}>
                + 记录新想法
              </Button>
            </div>
          </div>
        }
        master={
          <IdeaListSection
            allIdeas={state.allIdeas}
            ideas={state.filteredIdeas}
            categories={state.categories}
            categoryFilterId={state.categoryFilterId}
            loading={state.loadingIdeas}
            selectedId={state.selectedIdea?.id}
            filter={state.filter}
            query={state.query}
            onFilterChange={state.setFilter}
            onCategoryFilterChange={state.setCategoryFilterId}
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
            onEditIdea={() => state.setEditOpen(true)}
            onToggleShelve={(idea) =>
              state.handleSetIdeaStatus(idea, idea.status === 'active' ? 'shelved' : 'active')
            }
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
            onEditIdea={() => state.setEditOpen(true)}
            onToggleShelve={(idea) =>
              state.handleSetIdeaStatus(idea, idea.status === 'active' ? 'shelved' : 'active')
            }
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
        categories={state.categories}
        existingTags={state.existingTags}
        onClose={() => state.setCreateOpen(false)}
        onManageCategories={() => {
          state.setCreateOpen(false);
          state.setCategoriesOpen(true);
        }}
        onSubmit={state.handleCreate}
      />

      <EditIdeaDialog
        open={state.editOpen}
        idea={state.selectedIdea}
        categories={state.categories}
        existingTags={state.existingTags}
        submitting={state.updatingIdea}
        onClose={() => state.setEditOpen(false)}
        onSubmit={state.handleUpdateIdea}
      />

      <ManageCategoriesDialog
        open={state.categoriesOpen}
        categories={state.categories}
        creating={state.creatingCategory}
        updatingId={state.updatingCategoryId}
        deletingId={state.deletingCategoryId}
        onClose={() => state.setCategoriesOpen(false)}
        onCreate={state.handleCreateCategory}
        onRename={state.handleRenameCategory}
        onDelete={state.handleDeleteCategory}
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
