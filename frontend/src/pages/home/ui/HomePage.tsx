import { useTranslation } from 'react-i18next';

import { useLogoutAllMutation, useLogoutMutation, useSession } from '@/entities/session';

import { Button } from '@/shared/ui/button';

export function HomePage() {
  const session = useSession();
  const logoutMutation = useLogoutMutation();
  const logoutAllMutation = useLogoutAllMutation();
  const { t } = useTranslation('common');
  const isLoggingOut = logoutMutation.isPending || logoutAllMutation.isPending;

  return (
    <main className="mx-auto flex min-h-svh w-full max-w-4xl flex-col justify-center gap-6 p-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">{t('home.title')}</h1>
        <p className="text-muted-foreground text-sm">
          {t('home.welcome', { username: session.username })}
        </p>
      </div>

      <dl className="grid max-w-md gap-2 rounded-lg border p-4 text-sm">
        <div className="flex justify-between gap-4">
          <dt className="text-muted-foreground">{t('home.emailLabel')}</dt>
          <dd className="font-medium">{session.email}</dd>
        </div>
        <div className="flex justify-between gap-4">
          <dt className="text-muted-foreground">{t('home.roleLabel')}</dt>
          <dd className="font-medium">{session.role}</dd>
        </div>
      </dl>

      <div className="flex flex-wrap gap-3">
        <Button
          variant="outline"
          disabled={isLoggingOut}
          onClick={() => {
            logoutMutation.mutate();
          }}
        >
          {t('logout.button')}
        </Button>
        <Button
          variant="destructive"
          disabled={isLoggingOut}
          onClick={() => {
            logoutAllMutation.mutate();
          }}
        >
          {t('logoutAll.button')}
        </Button>
      </div>
    </main>
  );
}
