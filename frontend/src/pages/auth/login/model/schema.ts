import type { TFunction } from 'i18next';
import { z } from 'zod';

const MAX_USERNAME_LEN = 32;
const MAX_PASSWORD_BYTES = 72;
const textEncoder = new TextEncoder();

export const createLoginSchema = (t: TFunction<'auth'>) =>
  z.object({
    username: z
      .string()
      .trim()
      .min(1, { error: t('login.fields.username.errors.required') })
      .max(MAX_USERNAME_LEN, { error: t('login.fields.username.errors.max') }),
    password: z
      .string()
      .min(1, { error: t('login.fields.password.errors.required') })
      .refine((value) => textEncoder.encode(value).length <= MAX_PASSWORD_BYTES, {
        error: t('login.fields.password.errors.maxBytes'),
      }),
  });

export type Login = z.infer<ReturnType<typeof createLoginSchema>>;
