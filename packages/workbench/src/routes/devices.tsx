import { createRoute } from '@tanstack/react-router';
import { z } from 'zod';
import { DeviceHubPage } from '../features/devices';
import { rootRoute } from './__root';

const deviceSearch = z.object({
  host: z.string().optional(),
  tab: z
    .enum(['overview', 'services', 'processes', 'ports', 'files', 'terminal', 'settings'])
    .optional(),
});
export const devicesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/devices',
  validateSearch: (search) => deviceSearch.parse(search),
  component: function DeviceRoute() {
    const search = devicesRoute.useSearch();
    return <DeviceHubPage host={search.host} tab={search.tab ?? 'overview'} />;
  },
});
