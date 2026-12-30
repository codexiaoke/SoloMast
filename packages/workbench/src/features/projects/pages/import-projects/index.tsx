import { PageShell } from '../../../../shared/components/layout/page-shell';
import { PreviewDataBanner } from '../../../../shared/components/ui/preview-banner';
import { CandidateDedupeSection } from './sections/candidate-dedupe-section';
import { ManualRegisterSection } from './sections/manual-register-section';
import { useImportProjectsPage } from './use-import-projects-page';

/** Wizard page pairing real manual project registration with M2 candidate discovery preview. */
export function ImportProjectsPage() {
  const { candidates, handleConfirmCandidate, handleManualSubmit, openProject } =
    useImportProjectsPage();

  return (
    <PageShell
      eyebrow="老项目接回与新建"
      title="新建 / 接入项目"
      description="下方手动登记表单直接写入 PostgreSQL；本机目录与容器自动发现将在 M2（B6–B7）接入。"
    >
      <ManualRegisterSection onSubmit={handleManualSubmit} />
      <PreviewDataBanner
        milestone="本地目录与运行容器自动发现将在 M2（B6–B7）接入后端"
        detail="点击确认接入仍会为你向真实数据库创建一条项目档案"
      />
      <CandidateDedupeSection
        candidates={candidates}
        onConfirmImport={handleConfirmCandidate}
        onOpenExisting={openProject}
      />
    </PageShell>
  );
}
