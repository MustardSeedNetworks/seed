/**
 * RecoveryForm.headings.test.tsx — the page's heading outline never skips a level.
 *
 * The instructions panel arrives after the first render, so the outline differs
 * before and after the fetch resolves; axe's heading-order rule failed on it
 * intermittently in Storybook when the panel was an h3 under the page's h1.
 */
import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { RecoveryForm } from './RecoveryForm';

beforeEach(() => {
  vi.spyOn(globalThis, 'fetch').mockImplementation((async () => ({
    ok: true,
    status: 200,
    json: async () => ({
      triggerFile: '/var/lib/seed/recover',
      tokenFile: '/var/lib/seed/recovery-token',
      expiryTime: '2026-01-01T00:00:00Z',
      steps: ['Create the trigger file', 'Read the token'],
    }),
  })) as unknown as typeof fetch);
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe('RecoveryForm — heading outline', () => {
  it('steps down one level at a time once the instructions panel has loaded', async () => {
    render(<RecoveryForm onRecoveryComplete={() => {}} onBackToLogin={() => {}} />);

    await screen.findByText('Create the trigger file');
    const levels = screen
      .getAllByRole('heading')
      .map((heading) => Number(heading.tagName.slice(1)));

    expect(levels[0]).toBe(1);
    levels.slice(1).forEach((level, i) => {
      expect(level - (levels[i] ?? 0)).toBeLessThanOrEqual(1);
    });
    expect(levels.length).toBeGreaterThan(1);
  });
});
