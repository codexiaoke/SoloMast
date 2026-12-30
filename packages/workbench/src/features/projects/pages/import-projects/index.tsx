import { PageShell } from '../../../../shared/components/layout/page-shell';
import { BatchImportSection } from './sections/batch-import-section';
import { ManualRegisterSection } from './sections/manual-register-section';
import { useImportProjectsPage } from './use-import-projects-page';

/** Real project onboarding page combining manual creation with server-deduplicated batch import. */
export function ImportProjectsPage() {
  const state = useImportProjectsPage();

  return (
    <PageShell
      title="新建与接入项目"
      description="支持手动登记单个项目，或粘贴多个 Git 仓库 / 本地目录自动检测重复并合并。"
    >
      <BatchImportSection
        previews={state.previews}
        previewing={state.previewing}
        committing={state.committing}
        onPreview={state.handlePreviewBatch}
        onCommit={state.handleCommitBatch}
        onOpenExisting={state.openProject}
        onResetPreview={state.resetPreviews}
      />
      <ManualRegisterSection onSubmit={state.handleManualSubmit} />
    </PageShell>
  );
}
