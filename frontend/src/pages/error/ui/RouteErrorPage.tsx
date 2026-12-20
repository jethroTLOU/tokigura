import type { ErrorComponentProps } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { isApiError } from '@/shared/api';
import { Button } from '@/shared/ui/button';

export function RouteErrorPage({ error, reset }: ErrorComponentProps) {
  const { t } = useTranslation('common');
  const description = isApiError(error) ? error.message : t('error.description');

  return (
    <main className="flex min-h-svh flex-col items-center justify-center gap-4 p-6 text-center">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold">{t('error.title')}</h1>
        <p className="text-muted-foreground text-sm">{description}</p>
      </div>
      <Button onClick={reset} variant="outline">
        {t('error.retry')}
      </Button>
    </main>
  );
}
