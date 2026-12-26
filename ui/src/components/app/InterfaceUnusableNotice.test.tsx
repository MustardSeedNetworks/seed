/**
 * D-SEED-140: Seed stayed bound to en1, a dead Thunderbolt port, after the Mac
 * moved to Wi-Fi, and the operator saw only generic scan errors. The notice
 * names the interface and what is wrong, and offers each active interface.
 */
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import type { InterfaceSelectionResponse } from '../../types/generated/interface-selection-response';

let selection: InterfaceSelectionResponse;

vi.mock('../../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/client')>();
  return {
    ...actual,
    api: { get: async (): Promise<unknown> => selection },
  };
});

const { InterfaceUnusableNotice } = await import('./InterfaceUnusableNotice');

function renderNotice(onSwitch: (name: string) => void): void {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <InterfaceUnusableNotice currentInterface="en1" onSwitch={onSwitch} />
    </QueryClientProvider>,
  );
}

describe('InterfaceUnusableNotice', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en');
  });

  it('names the dead interface and switches to the active one chosen', async () => {
    selection = {
      interface: 'en1',
      isWireless: false,
      available: false,
      up: true,
      automatic: false,
      warning: 'The selected interface en1 has no link: no cable, or not joined to a network.',
      warningHint: 'Switch to an active interface: en0, en5.',
      activeInterfaces: ['en0', 'en5'],
    };
    const onSwitch = vi.fn();
    const user = userEvent.setup();
    renderNotice(onSwitch);

    const notice = await screen.findByTestId('interface-unusable');
    expect(notice).toHaveTextContent('The selected interface en1 has no link');
    expect(notice).toHaveTextContent('Switch to an active interface: en0, en5.');

    await user.click(screen.getByTestId('interface-unusable-switch-en0'));
    expect(onSwitch).toHaveBeenCalledWith('en0');
    expect(screen.getByTestId('interface-unusable-switch-en5')).toHaveTextContent('Switch to en5');
  });

  it('shows nothing while the selected interface can carry a scan', async () => {
    selection = { interface: 'en0', isWireless: true, available: true, up: true, automatic: false };
    renderNotice(vi.fn());

    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(screen.queryByTestId('interface-unusable')).not.toBeInTheDocument();
  });
});
