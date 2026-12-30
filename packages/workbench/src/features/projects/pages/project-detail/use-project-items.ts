import type { Project } from '@solomast/api-client';
import { useMemo } from 'react';
import { useWorkItems } from '../../../../core/work-items-api';
import { buildTree } from './work-item-tree';
import { type ItemFilters, itemRow, readLocalFields } from './work-items';

export function useProjectItems(project: Project, userId: string, sort: ItemFilters['sort']) {
  const { workspaceId, id: projectId } = project;
  const query = useWorkItems(workspaceId, { projectId });
  const legacy = useMemo(() => {
    // Local comments and old relationships predate project sharing. Never upload them implicitly.
    const key = ['solomast.work-items.v1', userId, workspaceId, projectId].join(':');
    try {
      return readLocalFields(localStorage.getItem(key));
    } catch {
      return {};
    }
  }, [userId, workspaceId, projectId]);
  const tree = useMemo(
    () =>
      buildTree(
        (query.data ?? []).map((item) => itemRow(item, project.slug, legacy[item.id])),
        sort,
      ),
    [query.data, project.slug, legacy, sort],
  );
  return { tree, query };
}
