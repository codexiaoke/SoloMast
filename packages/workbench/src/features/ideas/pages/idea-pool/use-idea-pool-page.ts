import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  type CreateIdeaInput,
  useConvertIdeaToProject,
  useCreateIdea,
  useIdeasList,
  useToggleIdeaStar,
  useTriggerIdeaResearch,
} from '../../api/use-ideas';

export type IdeaFilterId = 'all' | 'starred' | 'reported' | 'running' | 'none';

/** Orchestrates idea pool filtering, master-detail selection, report versions, and mutations. */
export function useIdeaPoolPage(initialIdeaId?: string) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [filter, setFilter] = useState<IdeaFilterId>('all');
  const [query, setQuery] = useState('');
  const [selectedId, setSelectedId] = useState<string>(initialIdeaId ?? 'idea_01j8a1x');
  const [reportIndex, setReportIndex] = useState(0);
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);

  const ideasQuery = useIdeasList(workspace.id);
  const createIdea = useCreateIdea(workspace.id);
  const toggleStar = useToggleIdeaStar(workspace.id);
  const triggerResearch = useTriggerIdeaResearch(workspace.id);
  const convertToProject = useConvertIdeaToProject(workspace.id);

  const allIdeas = ideasQuery.data ?? [];

  const filteredIdeas = useMemo(() => {
    const q = query.trim().toLowerCase();
    return allIdeas.filter((idea) => {
      if (filter === 'starred' && !idea.starred) return false;
      if (filter === 'reported' && idea.researchStatus !== 'reported') return false;
      if (filter === 'running' && idea.researchStatus !== 'running') return false;
      if (filter === 'none' && idea.researchStatus !== 'none') return false;
      if (!q) return true;
      return `${idea.title} ${idea.category} ${idea.tags.join(' ')} ${idea.summary}`
        .toLowerCase()
        .includes(q);
    });
  }, [allIdeas, filter, query]);

  const selectedIdea =
    allIdeas.find((idea) => idea.id === selectedId) ?? filteredIdeas[0] ?? allIdeas[0];

  const selectIdea = (ideaId: string, openDrawerOnMobile = false) => {
    setSelectedId(ideaId);
    setReportIndex(0);
    if (openDrawerOnMobile) setMobileDetailOpen(true);
  };

  const handleCreate = (input: CreateIdeaInput) => {
    createIdea.mutate(input, {
      onSuccess: (newId) => {
        setCreateOpen(false);
        setSelectedId(newId);
        setReportIndex(0);
        showToast('已记录新想法，可按需触发云端专项调研');
      },
    });
  };

  const handleStartResearch = (ideaId: string, modeLabel: string) => {
    triggerResearch.mutate(
      { ideaId, modeLabel },
      {
        onSuccess: () => {
          showToast(`已启动「${modeLabel}」后台任务，关闭网页仍会在云端执行`, {
            actionLabel: '查看任务',
            onAction: () => {
              void navigate({ to: '/operations', search: { tab: 'tasks' } });
            },
          });
        },
      },
    );
  };

  const handleConvert = (ideaId: string) => {
    convertToProject.mutate(ideaId, {
      onSuccess: (projectId) => {
        if (!projectId) return;
        showToast('已幂等转为正式项目并带入调研记忆', {
          actionLabel: '进入项目',
          onAction: () => {
            void navigate({
              to: '/projects/$projectId',
              params: { projectId },
              search: { tab: 'handover' },
            });
          },
        });
      },
    });
  };

  const openLinkedProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  return {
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
    handleToggleStar: (ideaId: string) => toggleStar.mutate(ideaId),
    handleStartResearch,
    handleConvert,
    openLinkedProject,
  };
}
