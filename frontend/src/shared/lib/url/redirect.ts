const DEFAULT_REDIRECT = '/';

export function sanitizeRedirect(target?: string): string {
  if (!target) {
    return DEFAULT_REDIRECT;
  }

  const trimmed = target.trim();
  if (
    !trimmed.startsWith('/') ||
    trimmed.startsWith('//') ||
    trimmed.includes('\\') ||
    Array.from(trimmed).some((ch) => {
      const code = ch.charCodeAt(0);
      return code <= 0x1f || code === 0x7f;
    })
  ) {
    return DEFAULT_REDIRECT;
  }

  try {
    const parsed = new URL(trimmed, 'http://localhost');
    if (
      parsed.origin !== 'http://localhost' ||
      parsed.pathname === '/login' ||
      parsed.pathname === '/register'
    ) {
      return DEFAULT_REDIRECT;
    }

    return `${parsed.pathname}${parsed.search}${parsed.hash}`;
  } catch {
    return DEFAULT_REDIRECT;
  }
}
