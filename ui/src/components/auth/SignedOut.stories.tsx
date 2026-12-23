import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, within } from 'storybook/test';
import { SignedOut } from './SignedOut';

/** The signed-out screens: sign-in, the recovery file, and passkey recovery. */
const meta = {
  title: 'Auth/SignedOut',
  component: SignedOut,
  args: {
    view: 'sign-in',
    navigation: { recheck: () => undefined, show: () => undefined },
  },
  parameters: { layout: 'fullscreen', a11y: { test: 'error' } },
} satisfies Meta<typeof SignedOut>;

export default meta;
type Story = StoryObj<typeof meta>;

export const SignIn: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId('login-submit')).toBeEnabled();
    await expect(canvas.queryByTestId('login-action-error')).toBeNull();
  },
};

export const RecoveryFile: Story = {
  args: { view: 'file-recovery' },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId('recovery-trigger-step')).toHaveTextContent(
      'sudo -u seed touch /var/lib/seed/recovery/recover',
    );
  },
};

export const RecoveryPasskey: Story = { args: { view: 'passkey-recovery' } };
