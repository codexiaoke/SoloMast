import { PageShell } from '../../../../shared/components/layout/page-shell';
import { CandidateDedupeSection } from './sections/candidate-dedupe-section';
import { ManualRegisterSection } from './sections/manual-register-section';
import { useImportProjectsPage } from './use-import-projects-page';

/** Wizard page for attaching existing local directories, Git repos, or running containers safely. */
export function ImportProjectsPage() {
  const { candidates, handleConfirmCandidate, handleManualSubmit, openProject } =
    useImportProjectsPage();

  return (
    <PageShell
      eyebrow="老项目接回与去重"
      title="接入已有项目"
      description="统一收拢散落在多台电脑、Git 仓库和云端容器里的历史项目，自动识别重复并在合并前由你确认。"
    >
      <CandidateDedupeSection
        candidates={candidates}
        onConfirmImport={handleConfirmCandidate}
        onOpenExisting={openProject}
      />
      <ManualRegisterSection onSubmit={handleManualSubmit} />
    </PageShell>
  );
}
