import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import { SetupPage } from './SetupPage';

/**
 * First-run setup: the shared wizard with Seed's copy and steps. Storybook's
 * msw serves a pending setup status, so it opens on the account step.
 */
const meta: Meta<typeof SetupPage> = {
  title: 'Setup/SetupPage',
  component: SetupPage,
  args: {
    onLogin: async () => ({ status: 'ok' }) as const,
    onDone: () => undefined,
  },
  parameters: { layout: 'fullscreen' },
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof SetupPage>;

/** As an operator first sees it: the host command, the offered name, no password. */
export const Account: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId('setup-code-step')).toHaveTextContent(
      'sudo -u seed cat /var/lib/seed/setup/setup-code',
    );
    await expect(canvas.getByTestId('setup-username')).toHaveValue('admin');
    await expect(canvas.getByTestId('setup-password')).toHaveValue('');
  },
};

/** The update choice, on by default, which the claim carries. */
export const Updates: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.type(await canvas.findByTestId('setup-token'), 'ABCDE-FGHJK-LMNPQ-RSTUV');
    await userEvent.type(canvas.getByTestId('setup-password'), 'Correct-Horse-Battery-9');
    await userEvent.click(canvas.getByTestId('setup-account-continue'));
    await expect(await canvas.findByTestId('setup-updates-on')).toBeChecked();
    await expect(canvas.getByTestId('setup-updates-off')).not.toBeChecked();
  },
};
