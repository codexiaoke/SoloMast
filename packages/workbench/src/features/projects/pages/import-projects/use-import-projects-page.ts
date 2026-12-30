import {
  type CommitProjectImportItem,
  formatApiError,
  type ImportCandidateInput,
  type ImportCandidatePreview,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  type ManualProjectInput,
  useCommitProjectImport,
  usePreviewProjectImport,
  useRegisterManualProject,
} from '../../api/use-project-import';

/** Orchestrates real manual project registration and server-deduplicated batch import. */
export function useImportProjectsPage() {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [previews, setPreviews] = useState<ImportCandidatePreview[]>([]);
  const previewImport = usePreviewProjectImport(workspace.id);
  const commitImport = useCommitProjectImport(workspace.id);
  const registerManual = useRegisterManualProject(workspace.id);

  const openProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  const handlePreviewBatch = (candidates: ImportCandidateInput[]) => {
    previewImport.mutate(candidates, {
      onSuccess: (res) => {
        setPreviews(res.items);
        const dupCount = res.items.filter((i) => Boolean(i.duplicateOfProjectId)).length;
        showToast(
          dupCount > 0
            ? `检测完成：发现 ${dupCount} 项疑似重复，请确认是否合并`
            : `检测完成：${res.items.length} 项均可直接新建`,
        );
      },
      onError: (err) => showToast(formatApiError(err, '预演检测失败')),
    });
  };

  const handleCommitBatch = (items: CommitProjectImportItem[]) => {
    commitImport.mutate(items, {
      onSuccess: (res) => {
        setPreviews([]);
        const firstProject = res.results.find((r) => Boolean(r.projectId));
        showToast(
          `导入完成：新建 ${res.createdCount} 个项目，合并 ${res.mergedCount} 个来源`,
          firstProject?.projectId
            ? {
                actionLabel: '打开项目',
                onAction: () => openProject(firstProject.projectId ?? ''),
              }
            : undefined,
        );
      },
      onError: (err) => showToast(formatApiError(err, '批量导入失败')),
    });
  };

  const handleManualSubmit = (input: ManualProjectInput) => {
    registerManual.mutate(input, {
      onSuccess: (projectId) => {
        showToast(`已创建项目「${input.name}」`, {
          actionLabel: '进入项目',
          onAction: () => openProject(projectId),
        });
      },
      onError: (err) => showToast(formatApiError(err, '创建项目失败')),
    });
  };

  return {
    previews,
    previewing: previewImport.isPending,
    committing: commitImport.isPending,
    handlePreviewBatch,
    handleCommitBatch,
    resetPreviews: () => setPreviews([]),
    handleManualSubmit,
    openProject,
  };
}
