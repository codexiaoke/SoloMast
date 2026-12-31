import { createRoute } from '@tanstack/react-router';

import { PublicDownloadPage } from '../features/releases';
import { rootRoute } from './__root';

/** Public visitor download portal route for published software releases. */
export const publicDownloadsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/public/downloads/$slug',
  component: function PublicDownloadsRoutePage() {
    const { slug } = publicDownloadsRoute.useParams();
    return <PublicDownloadPage slug={slug} />;
  },
});
