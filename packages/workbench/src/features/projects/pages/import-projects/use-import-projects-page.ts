import { useNavigate } from '@tanstack/react-router';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  type ManualProjectInput,
  useConfirmCandidateImport,
  useImportCandidates,
  useRegisterManualProject,
} from '../../api/use-project-import';

/** Orchestrates existing project discovery, duplicate merge confirmations, and manual registration. */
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
      onSuccess: ({ targetProjectId, merged }) => {
        showToast(
          merged ? `已去重并合并本地路径至现有项目` : `已接入历史项目「${name}」`,
          targetProjectId
            ? {
                actionLabel: '打开项目',
                onAction: () => openProject(targetProjectId),
              }
            : undefined,
        );
      },
    });
  };

  const handleManualSubmit = (input: ManualProjectInput) => {
    registerManual.mutate(input, {
      onSuccess: (projectId) => {
        showToast(`已登记项目「${input.name}」`, {
          actionLabel: '进入项目',
          onAction: () => openProject(projectId),
        });
      },
    });
  };

  return {
    candidates: candidates.data ?? [],
    handleConfirmCandidate,
    handleManualSubmit,
    openProject,
  };
}
