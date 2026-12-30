import { formatApiError } from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  type ManualProjectInput,
  useConfirmCandidateImport,
  useImportCandidates,
  useRegisterManualProject,
} from '../../api/use-project-import';

/** Orchestrates real manual project registration and M2 candidate discovery preview. */
export function useImportProjectsPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const candidates = useImportCandidates(workspace.id);
  const confirmImport = useConfirmCandidateImport(workspace.id);
  const registerManual = useRegisterManualProject(workspace.id);

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  const handleConfirmCandidate = (candidateId: string, name: string) => {
    confirmImport.mutate(candidateId, {
      onSuccess: ({ targetProjectId }) => {
        showToast(
          `已向数据库创建项目「${name}」`,
          targetProjectId
            ? {
                actionLabel: '打开项目',
                onAction: () => openProject(targetProjectId),
              }
            : undefined,
        );
      },
      onError: (err) => showToast(formatApiError(err, '导入项目失败')),
    });
  };

  const handleManualSubmit = (input: ManualProjectInput) => {
    registerManual.mutate(input, {
      onSuccess: (projectId) => {
        showToast(`已在 PostgreSQL 登记项目「${input.name}」`, {
          actionLabel: '进入项目',
          onAction: () => openProject(projectId),
        });
      },
      onError: (err) => showToast(formatApiError(err, '创建项目失败')),
    });
  };

  return {
    candidates: candidates.data ?? [],
    handleConfirmCandidate,
    handleManualSubmit,
    openProject,
  };
}
