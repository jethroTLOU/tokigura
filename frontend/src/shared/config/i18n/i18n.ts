import i18n from 'i18next';
import LanguageDetector from 'i18next-browser-languagedetector';
import Backend from 'i18next-http-backend';
import { initReactI18next } from 'react-i18next';
import { z } from 'zod';

import { supportedLanguages } from './constants';

function syncZodLocale(lng?: string) {
  const base = (lng ?? i18n.resolvedLanguage ?? 'en').split('-')[0];
  if (base === 'ru' && z.locales.ru) {
    z.config(z.locales.ru());
  } else if (base === 'uk' && z.locales.uk) {
    z.config(z.locales.uk());
  } else if (z.locales.en) {
    z.config(z.locales.en());
  }
}

i18n.on('initialized', () => syncZodLocale(i18n.resolvedLanguage));
i18n.on('languageChanged', syncZodLocale);

i18n
  .use(Backend)
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    supportedLngs: supportedLanguages.map((l) => l.key),
    nonExplicitSupportedLngs: true,
    fallbackLng: 'en',
    defaultNS: 'common',
    ns: ['common'],
    debug: import.meta.env.DEV,
    react: {
      useSuspense: false,
    },
    interpolation: {
      escapeValue: false,
    },
    backend: {
      loadPath: import.meta.env.DEV
        ? '/locales/{{lng}}/{{ns}}.json'
        : `/locales/{{lng}}/{{ns}}.json?v=${__BUILD_ID__}`,
    },
  });

syncZodLocale();

export async function loadNamespace(ns: string | string[]) {
  await i18n.loadNamespaces(ns);
}

export { i18n };
