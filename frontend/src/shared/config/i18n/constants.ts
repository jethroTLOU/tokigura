import en from './assets/en.svg?url';
import ru from './assets/ru.svg?url';
import uk from './assets/uk.svg?url';

type AppLanguage = 'en' | 'ru' | 'uk';

type LanguageConfig = {
  key: AppLanguage;
  name: string;
  flagUrl: string;
};

export const supportedLanguages = [
  {
    key: 'en',
    name: 'English',
    flagUrl: en,
  },
  {
    key: 'ru',
    name: 'Русский',
    flagUrl: ru,
  },
  {
    key: 'uk',
    name: 'Українська',
    flagUrl: uk,
  },
] as const satisfies LanguageConfig[];
