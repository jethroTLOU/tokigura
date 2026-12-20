import { createFileRoute, isRedirect, redirect } from '@tanstack/react-router';

import { AuthLayout } from '@/widgets/auth';

import { sessionQueries } from '@/entities/session';

import { loadNamespace } from '@/shared/config';

export const Route = createFileRoute('/_auth')({
  beforeLoad: async ({ context }) => {
    try {
      await context.queryClient.query(sessionQueries.me());
      throw redirect({ to: '/', replace: true });
    } catch (error) {
      if (isRedirect(error)) throw error;
    }
  },
  loader: async () => {
    await loadNamespace(['auth']);
  },
  component: AuthLayout,
});
