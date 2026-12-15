/**
 * RecoveryForm.headings.test.tsx — the page's heading outline never skips a level.
 *
 * axe's heading-order rule failed on this page in Storybook when the host-step
 * panel was an h3 under the page's h1.
 */
import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { RecoveryForm } from './RecoveryForm';

describe('RecoveryForm — heading outline', () => {
  it('steps down one level at a time with the host-step panel shown', () => {
    render(
      <RecoveryForm
        onRecoveryComplete={() => {}}
        onBackToLogin={() => {}}
        tokenStep={{
          file: '/var/lib/seed/recovery/recovery-token',
          command: 'sudo cat /var/lib/seed/recovery/recovery-token',
          shell: 'posix',
        }}
      />,
    );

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
