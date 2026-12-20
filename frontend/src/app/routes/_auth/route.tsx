import { createFileRoute, redirect } from '@tanstack/react-router';
import { z } from 'zod';

import { AuthLayout } from '@/widgets/auth';

import { sessionQueries } from '@/entities/session';

import { loadNamespace } from '@/shared/config';
import { sanitizeRedirect } from '@/shared/lib/url';

const authSearchSchema = z.object({
  redirect: z.string().optional().catch(undefined),
});

export const Route = createFileRoute('/_auth')({
  validateSearch: authSearchSchema,
  beforeLoad: async ({ context, search }) => {
    const session = await context.queryClient.query(sessionQueries.me());
    if (session) {
      throw redirect({ to: sanitizeRedirect(search.redirect), replace: true });
    }
  },
  loader: async () => {
    await loadNamespace(['auth']);
  },
  component: AuthLayout,
});
