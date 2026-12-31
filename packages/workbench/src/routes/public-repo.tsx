import { createRoute } from '@tanstack/react-router';
import { PublicRepoShell, repoSearch } from '../features/repos';
import { rootRoute } from './__root';

export const publicRepoRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/public/repos/$workspaceId/$name',
  validateSearch: repoSearch,
  component: function PublicRepo() {
    return (
      <PublicRepoShell {...publicRepoRoute.useParams()} search={publicRepoRoute.useSearch()} />
    );
  },
});
