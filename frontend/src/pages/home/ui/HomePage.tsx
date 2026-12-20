import { useTranslation } from 'react-i18next';

import { useSession } from '@/entities/session';

export function HomePage() {
  const session = useSession();
  const { t } = useTranslation('common');

  return (
    <main className="mx-auto flex min-h-svh w-full max-w-4xl flex-col justify-center gap-2 p-6">
      <h1 className="text-2xl font-bold">{t('home.title')}</h1>
      <p className="text-muted-foreground text-sm">
        {t('home.welcome', { username: session.username })}
      </p>
    </main>
  );
}
