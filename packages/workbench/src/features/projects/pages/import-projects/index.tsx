import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';
import { ManualRegisterSection } from './sections/manual-register-section';
import { useImportProjectsPage } from './use-import-projects-page';

/** Project creation page combining real manual registration with an unconnected discovery placeholder. */
export function ImportProjectsPage() {
  const { handleManualSubmit } = useImportProjectsPage();

  return (
    <PageShell
      eyebrow="项目登记"
      title="新建项目"
      description="填写基础信息立即创建项目档案，后续可在项目详情里持续维护阶段与交接记忆。"
    >
      <ManualRegisterSection onSubmit={handleManualSubmit} />
      <NotConnectedState
        title="自动发现本机项目与容器暂未接入"
        description="扫描本地代码目录与运行中容器并自动去重接入尚未接入后端，目前请使用上方表单直接创建项目。"
      />
    </PageShell>
  );
}
