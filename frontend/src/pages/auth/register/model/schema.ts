import type { TFunction } from 'i18next';
import { z } from 'zod';

const MIN_USERNAME_LEN = 3;
const MAX_USERNAME_LEN = 32;
const MAX_EMAIL_LEN = 254;
const MIN_PASSWORD_RUNES = 8;
const MAX_PASSWORD_BYTES = 72;
const USERNAME_REGEX = /^[A-Za-z0-9_.-]+$/;
const textEncoder = new TextEncoder();

export const createRegisterSchema = (t: TFunction<'auth'>) =>
  z
    .object({
      username: z
        .string()
        .trim()
        .min(MIN_USERNAME_LEN, { error: t('register.fields.username.errors.min') })
        .max(MAX_USERNAME_LEN, { error: t('register.fields.username.errors.max') })
        .regex(USERNAME_REGEX, { error: t('register.fields.username.errors.regex') }),
      email: z
        .string()
        .trim()
        .min(1, { error: t('register.fields.email.errors.required') })
        .max(MAX_EMAIL_LEN, { error: t('register.fields.email.errors.max') })
        .pipe(z.email({ error: t('register.fields.email.errors.invalid') })),
      password: z
        .string()
        .refine((value) => [...value].length >= MIN_PASSWORD_RUNES, {
          error: t('register.fields.password.errors.min'),
        })
        .refine((value) => textEncoder.encode(value).length <= MAX_PASSWORD_BYTES, {
          error: t('register.fields.password.errors.maxBytes'),
        }),
      confirmPassword: z
        .string()
        .min(1, { error: t('register.fields.confirmPassword.errors.required') }),
    })
    .refine((data) => data.password === data.confirmPassword, {
      error: t('register.fields.password.errors.mismatch'),
      path: ['confirmPassword'],
    });

export type Register = z.infer<ReturnType<typeof createRegisterSchema>>;
