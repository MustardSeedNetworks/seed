/**
 * The card's dates and ages follow Seed's language, not the browser's (jsdom's
 * is en-US), and change with it.
 */
import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import type { PublicIPResponse } from '../../types/generated/public-ip-response';
import { PublicIpCard } from './PublicIpCard';

const NOW = new Date(2026, 8, 7, 15, 0, 0);

const data: PublicIPResponse = {
  ipv4: '203.0.113.7',
  lastChecked: new Date(2026, 8, 7, 14, 55, 0).toISOString(),
  history: [
    {
      ip: '203.0.113.7',
      firstSeen: new Date(2026, 8, 1, 12, 0, 0).toISOString(),
      lastSeen: new Date(2026, 8, 7, 12, 0, 0).toISOString(),
    },
  ],
};

describe('PublicIpCard language', () => {
  beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: NOW });
    await i18n.changeLanguage('en');
  });

  afterEach(async () => {
    vi.useRealTimers();
    await i18n.changeLanguage('en');
  });

  it('reformats when the language changes', async () => {
    render(<PublicIpCard data={data} />);
    await userEvent.click(screen.getByRole('button', { name: /IP History/i }));
    expect(screen.getByText('5m ago')).toBeInTheDocument();
    expect(screen.getByText('9/1/2026 - 9/7/2026')).toBeInTheDocument();

    await act(() => i18n.changeLanguage('es'));
    expect(screen.getByText('hace 5 min')).toBeInTheDocument();
    expect(screen.getByText('1/9/2026 - 7/9/2026')).toBeInTheDocument();
  });
});
