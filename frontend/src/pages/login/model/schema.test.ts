import type { TFunction } from 'i18next';
import { describe, expect, it } from 'vitest';

import { createLoginSchema } from './schema';

const t = ((key: string) => key) as TFunction<'auth'>;

describe('createLoginSchema', () => {
  const schema = createLoginSchema(t);

  it('accepts valid credentials and trims username', () => {
    const result = schema.safeParse({ username: '  alice  ', password: 'secret' });
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data.username).toBe('alice');
    }
  });

  it('rejects empty username or username longer than 32 characters', () => {
    expect(schema.safeParse({ username: '   ', password: 'secret' }).success).toBe(false);
    expect(schema.safeParse({ username: 'a'.repeat(33), password: 'secret' }).success).toBe(false);
  });

  it('rejects empty password and password exceeding 72 UTF-8 bytes', () => {
    expect(schema.safeParse({ username: 'alice', password: '' }).success).toBe(false);
    expect(schema.safeParse({ username: 'alice', password: 'a'.repeat(73) }).success).toBe(false);
    // 37 Cyrillic chars = 74 UTF-8 bytes (> 72 byte bcrypt limit)
    expect(schema.safeParse({ username: 'alice', password: 'я'.repeat(37) }).success).toBe(false);
    // 36 Cyrillic chars = 72 UTF-8 bytes (allowed)
    expect(schema.safeParse({ username: 'alice', password: 'я'.repeat(36) }).success).toBe(true);
  });
});
