import { AuthGate } from '@mustardseednetworks/auth-ui/signin';
import type { Meta, StoryObj } from '@storybook/react-vite';
import type { JSX } from 'react';
import { expect, within } from 'storybook/test';
import { AccountSecurityCard } from './AccountSecurityCard';

const signedIn = {
  probe: async () => 'signed-in' as const,
  copy: { checking: 'Loading', unreachable: 'Unreachable', retry: 'Retry' },
  testIds: { checking: 'checking', unreachable: 'unreachable', retry: 'retry' },
};

/** The signed-in user's password, passkeys, authenticator app and sign-out. */
const meta = {
  title: 'Auth/AccountSecurityCard',
  component: AccountSecurityCard,
  parameters: { layout: 'centered', a11y: { test: 'error' } },
  decorators: [
    (StoryComponent: React.ComponentType): JSX.Element => (
      <AuthGate adapter={signedIn} renderSetup={() => null} renderSignedOut={() => null}>
        <div style={{ width: '420px' }}>
          <StoryComponent />
        </div>
      </AuthGate>
    ),
  ],
} satisfies Meta<typeof AccountSecurityCard>;

export default meta;
type Story = StoryObj<typeof meta>;

export const LocalAccount: Story = {
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await expect(await canvas.findByTestId('mfa-setup-totp')).toBeVisible();
    await expect(canvas.getByTestId('account-password-change')).toBeVisible();
    await expect(canvas.getByTestId('passkey-list')).toHaveTextContent('Work laptop');
  },
};
