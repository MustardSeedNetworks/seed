import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, fn, screen, userEvent, waitFor, within } from 'storybook/test';
import { emptyInput, TargetForm } from './TargetForm';

const meta: Meta<typeof TargetForm> = {
  title: 'Pages/PollingTargets/TargetForm',
  component: TargetForm,
  parameters: { layout: 'fullscreen' },
  args: {
    onSubmit: fn(async () => {}),
    onCancel: fn(),
  },
};

export default meta;
type Story = StoryObj<typeof meta>;

export const Create: Story = {
  args: { mode: 'create', initial: emptyInput() },
};

export const Edit: Story = {
  args: {
    mode: 'edit',
    initial: {
      name: 'core-sw-01',
      ipAddress: '10.44.10.2',
      snmpVersion: 'v2c',
      credentialsId: 'cred-core',
      pollIntervalSeconds: 300,
      enabled: true,
      collectorChain: ['system', 'if_table', 'lldp'],
    },
  },
};

/**
 * seed#2524: the dialog was a bare overlay with no focus trap, so a keyboard
 * user tabbed straight out of the form into the page behind it.
 */
export const KeyboardTrap: Story = {
  args: { mode: 'create', initial: emptyInput() },
  play: async ({ args }) => {
    const dialog = await screen.findByRole('dialog', { name: 'Add device' });
    const form = within(dialog);
    // A disabled control is skipped by Tab, and the select stays disabled
    // until the credential list answers.
    await waitFor(() => expect(form.getByLabelText(/^Credential/)).toBeEnabled());

    const close = form.getByRole('button', { name: 'Close' });
    await waitFor(() => expect(close).toHaveFocus());
    const inOrder = [
      form.getByLabelText(/^Name/),
      form.getByLabelText(/^IP address/),
      form.getByLabelText(/^SNMP version/),
      form.getByLabelText(/^Credential/),
      form.getByLabelText(/^Poll interval/),
      form.getByRole('checkbox'),
      form.getByRole('button', { name: 'Cancel' }),
      form.getByRole('button', { name: 'Add device' }),
    ];
    for (const control of inOrder) {
      await userEvent.tab();
      await expect(control).toHaveFocus();
    }
    await userEvent.tab();
    await expect(close).toHaveFocus();

    await userEvent.keyboard('{Escape}');
    await expect(args.onCancel).toHaveBeenCalled();
  },
};

/**
 * The shared Modal drew its scrim over its own panel, so every pointer click
 * inside the dialog landed on the scrim and anyone with a mouse could not save.
 * Only a real layout can say what sits under a point.
 */
export const PointerReachesTheForm: Story = {
  args: { mode: 'create', initial: emptyInput() },
  play: async ({ args }) => {
    const dialog = await screen.findByRole('dialog', { name: 'Add device' });
    const form = within(dialog);
    const controls = [
      form.getByLabelText(/^Name/),
      form.getByLabelText(/^IP address/),
      form.getByRole('button', { name: 'Cancel' }),
      form.getByRole('button', { name: 'Add device' }),
    ];
    for (const control of controls) {
      const { left, top, width, height } = control.getBoundingClientRect();
      const hit = document.elementFromPoint(left + width / 2, top + height / 2);
      expect(hit === control || control.contains(hit)).toBe(true);
    }

    const name = form.getByLabelText(/^Name/);
    await userEvent.click(name);
    await expect(name).toHaveFocus();

    await userEvent.click(form.getByRole('button', { name: 'Cancel' }));
    await expect(args.onCancel).toHaveBeenCalled();
  },
};
