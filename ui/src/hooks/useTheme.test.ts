import { setSystemColorScheme } from '@mustardseednetworks/ui-shared/test/browserStubs';
import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import html from '../../index.html?raw';
import { logger } from '../lib/logger';
import { themeStore, useTheme } from './useTheme';

// The store's own behaviour is tested in ui-shared; these hold seed's wiring:
// its storage key, its logger and its first-paint call.
beforeEach(() => {
  localStorage.clear();
  setSystemColorScheme('light');
  document.documentElement.classList.remove('dark');
});
afterEach(() => {
  vi.restoreAllMocks();
});

describe('seed theme store', () => {
  it('applies the theme stored under seed-theme before React mounts', () => {
    localStorage.setItem('seed-theme', 'dark');
    themeStore.applyStoredTheme();
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it.each(['dark', 'light'] as const)(
    'applies a saved %s preference over the opposite system scheme and leaves it stored',
    (saved) => {
      setSystemColorScheme(saved === 'dark' ? 'light' : 'dark');
      localStorage.setItem('seed-theme', saved);

      themeStore.applyStoredTheme();

      expect(document.documentElement.classList.contains('dark')).toBe(saved === 'dark');
      expect(localStorage.getItem('seed-theme')).toBe(saved);
    },
  );

  it('follows the system scheme live, in both directions, while the theme is system', () => {
    setSystemColorScheme('dark');
    const { result } = renderHook(() => useTheme());
    expect(result.current.isDark).toBe(true);

    act(() => setSystemColorScheme('light'));
    expect(result.current.isDark).toBe(false);
    expect(document.documentElement.classList.contains('dark')).toBe(false);

    act(() => setSystemColorScheme('dark'));
    expect(result.current.isDark).toBe(true);
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });

  it('persists a choice under seed-theme and shares it between readers', () => {
    const rail = renderHook(() => useTheme());
    const settings = renderHook(() => useTheme());
    expect(settings.result.current.theme).toBe('system');
    act(() => rail.result.current.toggleTheme());
    expect(settings.result.current.isDark).toBe(true);
    expect(localStorage.getItem('seed-theme')).toBe('dark');
  });

  it('logs a refused write through seed logger and keeps the choice for the page', () => {
    const warn = vi.spyOn(logger, 'warn').mockImplementation(() => undefined);
    vi.mocked(localStorage.setItem).mockImplementationOnce(() => {
      throw new DOMException('quota', 'QuotaExceededError');
    });
    const { result } = renderHook(() => useTheme());
    act(() => result.current.setTheme('dark'));
    expect(result.current.theme).toBe('dark');
    expect(warn).toHaveBeenCalledWith(
      expect.anything(),
      'localStorage write failed',
      expect.objectContaining({ key: 'seed-theme' }),
    );
  });
});

describe('index.html', () => {
  it('does not hard-code a theme class on <html>', () => {
    expect(html).not.toMatch(/<html[^>]*class=/);
  });

  it('has no inline script, which the script-src self CSP would block', () => {
    expect(html).not.toMatch(/<script(?![^>]*\bsrc=)/);
  });
});
