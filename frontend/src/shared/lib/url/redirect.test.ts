import { describe, expect, it } from 'vitest';

import { sanitizeRedirect } from './redirect';

describe('sanitizeRedirect', () => {
  it('returns valid internal paths with query and hash', () => {
    expect(sanitizeRedirect('/dashboard')).toBe('/dashboard');
    expect(sanitizeRedirect('/items/42?tab=info#top')).toBe('/items/42?tab=info#top');
    expect(sanitizeRedirect('  /settings  ')).toBe('/settings');
  });

  it('rejects external, protocol-relative, and malformed URLs', () => {
    expect(sanitizeRedirect('https://evil.com')).toBe('/');
    expect(sanitizeRedirect('//evil.com')).toBe('/');
    expect(sanitizeRedirect('javascript:alert(1)')).toBe('/');
    expect(sanitizeRedirect('/\\evil.com')).toBe('/');
    expect(sanitizeRedirect('/ok\r\nLocation: https://evil.com')).toBe('/');
  });

  it('rejects auth pages to prevent redirect loops', () => {
    expect(sanitizeRedirect('/login')).toBe('/');
    expect(sanitizeRedirect('/register')).toBe('/');
    expect(sanitizeRedirect('/login?redirect=/')).toBe('/');
  });

  it('falls back to / when undefined or empty', () => {
    expect(sanitizeRedirect(undefined)).toBe('/');
    expect(sanitizeRedirect('')).toBe('/');
    expect(sanitizeRedirect('   ')).toBe('/');
  });
});
