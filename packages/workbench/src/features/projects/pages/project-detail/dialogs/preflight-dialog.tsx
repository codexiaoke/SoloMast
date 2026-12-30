import type { ProjectRecord } from '../../../../../core/workbench-store';
import { Button } from '../../../../../shared/components/ui/button';
import { Modal } from '../../../../../shared/components/ui/dialog-shells';
import { DiffViewer } from '../../../../../shared/components/ui/diff-viewer';

export interface PreflightDialogProps {
  open: boolean;
  project: ProjectRecord;
  onClose: () => void;
  onSubmit: () => void;
}

/** Unified release preflight preview modal enforcing human approval before production execution. */
export function PreflightDialog({ open, project, onClose, onSubmit }: PreflightDialogProps) {
  const prodEnv = project.envs[0];
  return (
    <Modal
      open={open}
      onClose={onClose}
      title={`发布预演 · ${project.name}`}
      subtitle="统一预演仅锁定镜像、迁移与回滚方案，不会直接触发生产变更"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            取消
          </Button>
          <Button variant="primary" onClick={onSubmit}>
            提交至审批台
          </Button>
        </>
      }
    >
      <div className="space-y-3.5">
        <DiffViewer
          title="变更预演 Diff（只读锁定）"
          meta={`${prodEnv?.host ?? 'hk-vps-01'} · ${project.branch}`}
          lines={[
            { kind: 'ctx', text: `  project: ${project.name} (${project.id})` },
            { kind: 'del', text: `- current_version: ${prodEnv?.version ?? 'v1.0.0'}` },
            { kind: 'add', text: `+ release_branch: ${project.branch} (verified snapshot)` },
            { kind: 'add', text: '+ pre_backup: automatic PostgreSQL snapshot before migration' },
            {
              kind: 'mod',
              text: `~ domain: ${prodEnv?.domain ?? '未配置'} (zero-downtime Caddy reload)`,
            },
          ]}
        />
        <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
          提交后将生成一次性审批单，需你在网页端或手机端二次核对并输入 6 位 TOTP 验证码后方可执行。
        </p>
      </div>
    </Modal>
  );
}
