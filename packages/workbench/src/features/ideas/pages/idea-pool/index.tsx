import { SplitWorkbench } from '../../../../shared/components/layout/page-shell';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { Drawer } from '../../../../shared/components/ui/dialog-shells';
import { CreateIdeaDialog } from './dialogs/create-idea-dialog';
import { IdeaListSection } from './sections/idea-list-section';
import { IdeaResearchSection } from './sections/idea-research-section';
import { useIdeaPoolPage } from './use-idea-pool-page';

export interface IdeaPoolPageProps {
  initialIdeaId?: string;
}

/** Persistent split workbench for capturing ideas, comparing research versions, and converting to projects. */
export function IdeaPoolPage({ initialIdeaId }: IdeaPoolPageProps) {
  const {
    allIdeas,
    filteredIdeas,
    selectedIdea,
    filter,
    setFilter,
    query,
    setQuery,
    reportIndex,
    setReportIndex,
    mobileDetailOpen,
    setMobileDetailOpen,
    createOpen,
    setCreateOpen,
    selectIdea,
    handleCreate,
    handleToggleStar,
    handleStartResearch,
    handleConvert,
    openLinkedProject,
  } = useIdeaPoolPage(initialIdeaId);

  return (
    <>
      <SplitWorkbench
        subbar={
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <h1 className="text-[14.5px] font-semibold text-[var(--sm-text)]">想法池</h1>
              <Badge tone="neutral">{allIdeas.length} 条记录</Badge>
              <span className="hidden text-[12px] text-[var(--sm-text-muted)] sm:inline">
                轻量记录灵感 · 按需云端调研 · 一键幂等立项
              </span>
            </div>
            <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
              + 记录新想法
            </Button>
          </div>
        }
        master={
          <IdeaListSection
            allIdeas={allIdeas}
            ideas={filteredIdeas}
            selectedId={selectedIdea?.id}
            filter={filter}
            query={query}
            onFilterChange={setFilter}
            onQueryChange={setQuery}
            onSelect={(id) => selectIdea(id, window.innerWidth < 768)}
            onToggleStar={handleToggleStar}
          />
        }
        detail={
          <IdeaResearchSection
            idea={selectedIdea}
            reportIndex={reportIndex}
            onReportIndexChange={setReportIndex}
            onStartResearch={handleStartResearch}
            onConvert={handleConvert}
            onOpenProject={openLinkedProject}
          />
        }
      />

      <Drawer
        open={mobileDetailOpen && Boolean(selectedIdea)}
        onClose={() => setMobileDetailOpen(false)}
        title={selectedIdea?.title ?? '想法详情'}
        subtitle={selectedIdea?.researchLabel}
      >
        <div className="-mx-4 -my-4">
          <IdeaResearchSection
            idea={selectedIdea}
            reportIndex={reportIndex}
            onReportIndexChange={setReportIndex}
            onStartResearch={handleStartResearch}
            onConvert={handleConvert}
            onOpenProject={(projectId) => {
              setMobileDetailOpen(false);
              openLinkedProject(projectId);
            }}
            hideHeaderTitle
          />
        </div>
      </Drawer>

      <CreateIdeaDialog
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onSubmit={handleCreate}
      />
    </>
  );
}
