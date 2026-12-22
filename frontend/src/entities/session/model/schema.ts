import { z } from 'zod';

const UserRoleSchema = z.enum(['user', 'admin']);

export const SessionSchema = z.object({
  id: z.uuidv7(),
  username: z.string(),
  email: z.email(),
  role: UserRoleSchema,
  avatar: z.url().nullable(),
});

export type Session = z.infer<typeof SessionSchema>;
