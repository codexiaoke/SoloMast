import {
  formatApiError,
  type MutableIdeaStatus,
  type UpdateIdeaRequest,
} from '@solomast/api-client';
import { useNavigate } from '@tanstack/react-router';
import { useMemo, useState } from 'react';

import { useWorkspace } from '../../../../core/workspace-context';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import {
  type CreateIdeaInput,
  type IdeaViewItem,
  type StartResearchFormInput,
  useConvertIdeaToProject,
  useCreateIdea,
  useCreateIdeaCategory,
  useDeleteIdeaCategory,
  useIdeaCategories,
  useIdeaResearchModels,
  useIdeaResearchReports,
  useIdeasList,
  useToggleIdeaStar,
  useTriggerIdeaResearch,
  useUpdateIdea,
  useUpdateIdeaCategory,
} from '../../api/use-ideas';

export type IdeaFilterId = 'all' | 'starred' | 'running' | 'converted' | 'active';

/** Orchestrates real PostgreSQL Idea Pool filtering, reports, River research, and project conversion. */
export function useIdeaPoolPage(initialIdeaId?: string) {
  const { workspace } = useWorkspace();
  const navigate = useNavigate();
  const showToast = useToastStore((s) => s.show);

  const [filter, setFilter] = useState<IdeaFilterId>('all');
  const [categoryFilterId, setCategoryFilterId] = useState<string>('');
  const [query, setQuery] = useState('');
  const [selectedId, setSelectedId] = useState<string>(initialIdeaId ?? '');
  const [reportIndex, setReportIndex] = useState(0);
  const [mobileDetailOpen, setMobileDetailOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [categoriesOpen, setCategoriesOpen] = useState(false);
  const [researchOpen, setResearchOpen] = useState(false);
  const [updatingCategoryId, setUpdatingCategoryId] = useState<string | null>(null);
  const [deletingCategoryId, setDeletingCategoryId] = useState<string | null>(null);

  const ideasQuery = useIdeasList(workspace.id);
  const categoriesQuery = useIdeaCategories(workspace.id);
  const modelsQuery = useIdeaResearchModels(workspace.id);
  const createIdea = useCreateIdea(workspace.id);
  const updateIdea = useUpdateIdea(workspace.id);
  const createCategory = useCreateIdeaCategory(workspace.id);
  const updateCategory = useUpdateIdeaCategory(workspace.id);
  const deleteCategory = useDeleteIdeaCategory(workspace.id);
  const toggleStar = useToggleIdeaStar(workspace.id);
  const triggerResearch = useTriggerIdeaResearch(workspace.id);
  const convertToProject = useConvertIdeaToProject(workspace.id);

  const allIdeas = ideasQuery.data ?? [];
  const categories = categoriesQuery.data ?? [];

  const existingTags = useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const idea of allIdeas) {
      for (const raw of idea.tags) {
        const tag = raw.trim();
        if (!tag || seen.has(tag.toLowerCase())) continue;
        seen.add(tag.toLowerCase());
        list.push(tag);
      }
    }
    return list;
  }, [allIdeas]);

  const filteredIdeas = useMemo(() => {
    const q = query.trim().toLowerCase();
    return allIdeas.filter((idea) => {
      if (filter === 'starred' && !idea.starred) return false;
      if (filter === 'running' && idea.researchStatus !== 'running') return false;
      if (filter === 'converted' && idea.researchStatus !== 'converted') return false;
      if (filter === 'active' && idea.researchStatus !== 'active') return false;
      if (categoryFilterId && idea.categoryId !== categoryFilterId) return false;
      if (!q) return true;
      return `${idea.title} ${idea.category} ${idea.tags.join(' ')} ${idea.summary}`
        .toLowerCase()
        .includes(q);
    });
  }, [allIdeas, categoryFilterId, filter, query]);

  const selectedIdea =
    allIdeas.find((idea) => idea.id === selectedId) ?? filteredIdeas[0] ?? allIdeas[0];

  const reportsQuery = useIdeaResearchReports(workspace.id, selectedIdea?.id ?? '');

  const selectIdea = (ideaId: string, openDrawerOnMobile = false) => {
    setSelectedId(ideaId);
    setReportIndex(0);
    if (openDrawerOnMobile) setMobileDetailOpen(true);
  };

  const handleCreate = (input: CreateIdeaInput) => {
    createIdea.mutate(input, {
      onSuccess: (created) => {
        setCreateOpen(false);
        setSelectedId(created.id);
        setReportIndex(0);
        showToast('已保存新想法，可按需指定模型发起后台调研');
      },
      onError: (err) => showToast(formatApiError(err, '创建想法失败')),
    });
  };

  const handleCreateCategory = (name: string) => {
    createCategory.mutate(name, {
      onSuccess: (created) => showToast(`已新增分类「${created.name}」`),
      onError: (err) => showToast(formatApiError(err, '创建分类失败')),
    });
  };

  const handleRenameCategory = (categoryId: string, name: string) => {
    setUpdatingCategoryId(categoryId);
    updateCategory.mutate(
      { categoryId, name },
      {
        onSuccess: (updated) => showToast(`已重命名分类为「${updated.name}」`),
        onError: (err) => showToast(formatApiError(err, '重命名分类失败')),
        onSettled: () => setUpdatingCategoryId(null),
      },
    );
  };

  const handleDeleteCategory = (categoryId: string, name: string) => {
    setDeletingCategoryId(categoryId);
    deleteCategory.mutate(categoryId, {
      onSuccess: () => {
        if (categoryFilterId === categoryId) setCategoryFilterId('');
        showToast(`已删除分类「${name}」`);
      },
      onError: (err) => showToast(formatApiError(err, '删除分类失败')),
      onSettled: () => setDeletingCategoryId(null),
    });
  };

  const handleToggleStar = (idea: IdeaViewItem) => {
    toggleStar.mutate(
      { ideaId: idea.id, nextStarred: !idea.starred },
      { onError: (err) => showToast(formatApiError(err, '更新星标失败')) },
    );
  };

  const handleUpdateIdea = (ideaId: string, body: UpdateIdeaRequest) => {
    updateIdea.mutate(
      { ideaId, body },
      {
        onSuccess: () => {
          setEditOpen(false);
          showToast('已更新想法内容');
        },
        onError: (err) => showToast(formatApiError(err, '更新想法失败')),
      },
    );
  };

  const handleSetIdeaStatus = (idea: IdeaViewItem, nextStatus: MutableIdeaStatus) => {
    updateIdea.mutate(
      { ideaId: idea.id, body: { status: nextStatus } },
      {
        onSuccess: () => showToast(nextStatus === 'active' ? '已恢复为待评估想法' : '已搁置该想法'),
        onError: (err) => showToast(formatApiError(err, '更新想法状态失败')),
      },
    );
  };

  const handleStartResearch = (input: StartResearchFormInput) => {
    triggerResearch.mutate(input, {
      onSuccess: (res) => {
        setResearchOpen(false);
        showToast(`已入队后台调研任务（${res.taskId}），关闭浏览器仍会在云端运行`, {
          actionLabel: '查看任务',
          onAction: () => {
            void navigate({ to: '/operations', search: { tab: 'tasks', selectedId: res.taskId } });
          },
        });
      },
      onError: (err) => showToast(formatApiError(err, '发起后台调研失败')),
    });
  };

  const handleConvert = (ideaId: string) => {
    convertToProject.mutate(ideaId, {
      onSuccess: (res) => {
        showToast(
          res.created
            ? '已幂等转为正式项目，并自动携带调研报告进入项目记忆'
            : '该想法已关联项目，已直接为你定位',
          {
            actionLabel: '进入项目',
            onAction: () => {
              void navigate({
                to: '/projects/$projectId',
                params: { projectId: res.projectId },
                search: { tab: 'handover' },
              });
            },
          },
        );
      },
      onError: (err) => showToast(formatApiError(err, '转立项失败')),
    });
  };

  const openLinkedProject = (projectId: string) => {
    void navigate({
      to: '/projects/$projectId',
      params: { projectId },
      search: { tab: 'handover' },
    });
  };

  const openModelsPage = () => {
    setResearchOpen(false);
    void navigate({ to: '/agents', search: { tab: 'models' } });
  };

  return {
    allIdeas,
    filteredIdeas,
    categories,
    existingTags,
    loadingIdeas: ideasQuery.isLoading,
    creatingIdea: createIdea.isPending,
    creatingCategory: createCategory.isPending,
    updatingCategoryId,
    deletingCategoryId,
    selectedIdea,
    reports: reportsQuery.data ?? [],
    loadingReports: reportsQuery.isLoading,
    models: modelsQuery.data ?? [],
    filter,
    setFilter,
    categoryFilterId,
    setCategoryFilterId,
    query,
    setQuery,
    reportIndex,
    setReportIndex,
    mobileDetailOpen,
    setMobileDetailOpen,
    createOpen,
    setCreateOpen,
    editOpen,
    setEditOpen,
    updatingIdea: updateIdea.isPending,
    categoriesOpen,
    setCategoriesOpen,
    researchOpen,
    setResearchOpen,
    startingResearch: triggerResearch.isPending,
    converting: convertToProject.isPending,
    selectIdea,
    handleCreate,
    handleUpdateIdea,
    handleSetIdeaStatus,
    handleCreateCategory,
    handleRenameCategory,
    handleDeleteCategory,
    handleToggleStar,
    handleStartResearch,
    handleConvert,
    openLinkedProject,
    openModelsPage,
  };
}
