import { RouterProvider } from '@tanstack/react-router';
import { lazy, Suspense, useEffect } from 'react';
import { I18nextProvider } from 'react-i18next';

import { router } from '@/app/router';

import { sessionQueries } from '@/entities/session';

import { onAuthEvent, queryClient } from '@/shared/api';
import { i18n } from '@/shared/config';
import { Toaster } from '@/shared/ui/sonner';
import { TooltipProvider } from '@/shared/ui/tooltip';

import { QueryProvider } from './QueryProvider';
import { ThemeProvider } from './ThemeProvider';

const Devtools = import.meta.env.DEV
  ? lazy(() => import('./AppDevtools').then((module) => ({ default: module.AppDevtools })))
  : null;

export function App() {
  useEffect(() => {
    return onAuthEvent((event) => {
      if (event === 'logout') {
        queryClient.clear();
        queryClient.setQueryData(sessionQueries.me().queryKey, null);
        void router.navigate({ to: '/login', replace: true });
      } else {
        void queryClient
          .invalidateQueries({ queryKey: sessionQueries.all() })
          .then(() => router.invalidate());
      }
    });
  }, []);

  return (
    <I18nextProvider i18n={i18n}>
      <ThemeProvider>
        <TooltipProvider>
          <QueryProvider>
            <RouterProvider router={router} />
            <Toaster />
            {Devtools ? (
              <Suspense fallback={null}>
                <Devtools />
              </Suspense>
            ) : null}
          </QueryProvider>
        </TooltipProvider>
      </ThemeProvider>
    </I18nextProvider>
  );
}
