import { RouterProvider } from '@tanstack/react-router';
import { lazy, Suspense } from 'react';
import { I18nextProvider } from 'react-i18next';

import { router } from '@/app/router';

import { i18n } from '@/shared/config';
import { Toaster } from '@/shared/ui/sonner';

import { QueryProvider } from './QueryProvider';
import { ThemeProvider } from './ThemeProvider';

const Devtools = import.meta.env.DEV
  ? lazy(() => import('./AppDevtools').then((module) => ({ default: module.AppDevtools })))
  : null;

export function App() {
  return (
    <I18nextProvider i18n={i18n}>
      <ThemeProvider>
        <QueryProvider>
          <RouterProvider router={router} />
          <Toaster />
          {Devtools ? (
            <Suspense fallback={null}>
              <Devtools />
            </Suspense>
          ) : null}
        </QueryProvider>
      </ThemeProvider>
    </I18nextProvider>
  );
}
