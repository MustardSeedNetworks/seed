/**
 * D-SEED-140: Seed stayed bound to en1, a dead Thunderbolt port, after the Mac
 * moved to Wi-Fi, and the operator saw only generic scan errors. The notice
 * names the interface and what is wrong, and offers each active interface.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../i18n';
import type { InterfaceSelectionResponse } from '../../types/generated/interface-selection-response';
import { InterfaceUnusableNotice } from './InterfaceUnusableNotice';

let selection: InterfaceSelectionResponse;

function renderNotice(onSwitch: (name: string) => void): void {
  render(<InterfaceUnusableNotice selection={selection} onSwitch={onSwitch} />);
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
    expect(notice).toHaveTextContent('Next step: Switch to an active interface: en0, en5.');

    await user.click(screen.getByTestId('interface-unusable-switch-en0'));
    expect(onSwitch).toHaveBeenCalledWith('en0');
    expect(screen.getByTestId('interface-unusable-switch-en5')).toHaveTextContent('Switch to en5');
  });

  it('says which interface it waits for, also when the stand-in works', () => {
    selection = {
      interface: 'en0',
      isWireless: true,
      available: true,
      up: true,
      automatic: false,
      awaited: 'en7',
      awaitedMessage: 'en7, the interface you chose, is not there. Seed uses en0 until it returns.',
    };
    renderNotice(vi.fn());
    expect(screen.getByTestId('interface-awaited')).toHaveTextContent('until it returns');
    expect(screen.queryByTestId('interface-unusable')).not.toBeInTheDocument();
  });

  it('says that a working interface still needs an approval, and how to give it', () => {
    selection = {
      interface: 'eth0.200',
      isWireless: false,
      available: true,
      up: true,
      automatic: true,
      notApproved: 'Seed may not run an active discovery scan on eth0.200.',
      notApprovedHint: 'Run `sudo seed interface approve eth0.200`.',
    };
    renderNotice(vi.fn());
    const notice = screen.getByTestId('interface-not-approved');
    expect(notice).toHaveTextContent('Seed may not run an active discovery scan on eth0.200.');
    expect(notice).toHaveTextContent('Next step: Run `sudo seed interface approve eth0.200`.');
  });

  it('shows nothing while the selected interface can carry a scan', async () => {
    selection = { interface: 'en0', isWireless: true, available: true, up: true, automatic: false };
    renderNotice(vi.fn());

    expect(screen.queryByTestId('interface-unusable')).not.toBeInTheDocument();
  });
});
