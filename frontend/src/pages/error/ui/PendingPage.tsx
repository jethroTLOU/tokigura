import { useTranslation } from 'react-i18next';

export function PendingPage() {
  const { t } = useTranslation('common');

  return (
    <main className="flex min-h-svh items-center justify-center p-6">
      <p className="text-muted-foreground text-sm">{t('loading')}</p>
    </main>
  );
}
