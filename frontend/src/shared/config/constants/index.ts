import { z } from 'zod';

const envSchema = z.object({
  VITE_API_URL: z
    .string()
    .trim()
    .min(1)
    .default('/api')
    .transform((value) => (value.length > 1 ? value.replace(/\/+$/, '') : value)),
});

const env = envSchema.parse({
  VITE_API_URL: import.meta.env.VITE_API_URL || undefined,
});

export const APP_NAME = 'Tokigura';
export const API_URL = env.VITE_API_URL;
