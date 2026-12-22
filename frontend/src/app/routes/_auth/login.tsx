import { createFileRoute } from '@tanstack/react-router';

import { LoginPage } from '@/pages/auth/login';

import { sanitizeRedirect } from '@/shared/lib/url';

function LoginRoute() {
  const { redirect } = Route.useSearch();
  return <LoginPage redirectTo={sanitizeRedirect(redirect)} />;
}

export const Route = createFileRoute('/_auth/login')({
  staticData: {
    authVariant: 'login',
  },
  component: LoginRoute,
});
