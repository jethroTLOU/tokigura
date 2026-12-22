import type { TFunction } from 'i18next';
import { describe, expect, it } from 'vitest';

import { createRegisterSchema } from './schema';

const t = ((key: string) => key) as TFunction<'auth'>;

describe('createRegisterSchema', () => {
  const schema = createRegisterSchema(t);

  const valid = {
    username: 'alice_01.test-user',
    email: 'alice@example.com',
    password: 'password123',
    confirmPassword: 'password123',
  };

  it('accepts valid registration data matching backend constraints', () => {
    const result = schema.safeParse({
      ...valid,
      username: '  alice_01  ',
      email: '  alice@example.com  ',
    });
    expect(result.success).toBe(true);
    if (result.success) {
      expect(result.data.username).toBe('alice_01');
      expect(result.data.email).toBe('alice@example.com');
    }
  });

  it('enforces username length and allowed charset (no @ or +)', () => {
    expect(schema.safeParse({ ...valid, username: 'ab' }).success).toBe(false);
    expect(schema.safeParse({ ...valid, username: 'a'.repeat(33) }).success).toBe(false);
    expect(schema.safeParse({ ...valid, username: 'alice@mail' }).success).toBe(false);
    expect(schema.safeParse({ ...valid, username: 'alice+tag' }).success).toBe(false);
  });

  it('enforces email max length of 254 characters', () => {
    const longEmail = `${'a'.repeat(245)}@example.com`;
    expect(longEmail.length).toBeGreaterThan(254);
    expect(schema.safeParse({ ...valid, email: longEmail }).success).toBe(false);
    expect(schema.safeParse({ ...valid, email: 'not-an-email' }).success).toBe(false);
  });

  it('enforces 8 Unicode rune minimum and 72 UTF-8 byte maximum for password', () => {
    expect(
      schema.safeParse({ ...valid, password: 'short', confirmPassword: 'short' }).success,
    ).toBe(false);

    // 8 Cyrillic runes = 16 bytes -> valid
    const eightCyrillic = 'пароль12';
    expect(
      schema.safeParse({ ...valid, password: eightCyrillic, confirmPassword: eightCyrillic })
        .success,
    ).toBe(true);

    // 19 4-byte emoji = 76 UTF-8 bytes -> invalid
    const tooManyBytes = '🔐'.repeat(19);
    expect(
      schema.safeParse({ ...valid, password: tooManyBytes, confirmPassword: tooManyBytes }).success,
    ).toBe(false);

    // 18 4-byte emoji = 72 UTF-8 bytes -> valid
    const exactBytes = '🔐'.repeat(18);
    expect(
      schema.safeParse({ ...valid, password: exactBytes, confirmPassword: exactBytes }).success,
    ).toBe(true);
  });

  it('rejects password mismatch', () => {
    const result = schema.safeParse({ ...valid, confirmPassword: 'different-password' });
    expect(result.success).toBe(false);
  });
});
