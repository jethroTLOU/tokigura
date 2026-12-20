import { createRouter } from '@tanstack/react-router';

import { NotFoundPage, PendingPage, RouteErrorPage } from '@/pages/error';

import { queryClient } from '@/shared/api';

import { routeTree } from './routeTree.gen';

export const router = createRouter({
  routeTree,
  context: { queryClient },
  scrollRestoration: true,
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
  defaultNotFoundComponent: NotFoundPage,
  defaultPendingComponent: PendingPage,
  defaultErrorComponent: RouteErrorPage,
});

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
  interface StaticDataRouteOption {
    authVariant?: 'login' | 'register';
  }
}
