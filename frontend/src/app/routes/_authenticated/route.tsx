import { createFileRoute, redirect } from '@tanstack/react-router';

import { DashboardShell } from '@/widgets/dashboard-shell';

import { sessionQueries } from '@/entities/session';

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ context, location }) => {
    const session = await context.queryClient.query(sessionQueries.me());
    if (!session) {
      throw redirect({
        to: '/login',
        search: location.href && location.href !== '/' ? { redirect: location.href } : {},
        replace: true,
      });
    }
  },
  component: DashboardShell,
});
