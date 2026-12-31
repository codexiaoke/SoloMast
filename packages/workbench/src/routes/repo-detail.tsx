import { createRoute, Outlet } from '@tanstack/react-router';
import {
  REPO_MODULE_SEGMENTS,
  REPO_MODULES_META,
  type RepoModuleKey,
} from '../core/repo-space-types';
import { RepoCodePage, RepoCommitsPage, RepoModulePage, repoSearch } from '../features/repos';
import { rootRoute } from './__root';

const layout = createRoute({
  getParentRoute: () => rootRoute,
  path: '/repos/$repositoryId',
  component: Outlet,
});
function moduleRoute(key: RepoModuleKey) {
  const route = createRoute({
    getParentRoute: () => layout,
    path: `/${REPO_MODULE_SEGMENTS[key]}`,
    validateSearch: repoSearch,
    component: function Module() {
      const props = { ...layout.useParams(), search: route.useSearch() };
      if (key === 'code') return <RepoCodePage {...props} />;
      if (key === 'commits') return <RepoCommitsPage {...props} />;
      return <RepoModulePage {...props} module={key} />;
    },
  });
  return route;
}
export const repoDetailRoute = layout.addChildren(
  REPO_MODULES_META.map(({ key }) => moduleRoute(key)),
);
