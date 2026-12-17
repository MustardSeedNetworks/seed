import type { Meta, StoryObj } from '@storybook/react-vite';
import { RecoveryForm } from './RecoveryForm';

const meta = {
  title: 'Auth/RecoveryForm',
  component: RecoveryForm,
  parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof RecoveryForm>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    onRecoveryComplete: () => {},
    onBackToLogin: () => {},
    expiresAt: new Date(Date.now() + 600_000).toISOString(),
    triggerStep: {
      file: '/var/lib/seed/recovery/recover',
      command: 'sudo -u seed touch /var/lib/seed/recovery/recover',
      shell: 'posix',
    },
    tokenStep: {
      file: '/var/lib/seed/recovery/recovery-token',
      command: 'sudo -u seed cat /var/lib/seed/recovery/recovery-token',
      shell: 'posix',
    },
  },
};

export const RequestToken: Story = {
  args: {
    onRecoveryComplete: () => {},
    onBackToLogin: () => {},
    triggerStep: {
      file: 'C:\\ProgramData\\Seed\\recovery\\recover',
      command: "New-Item -ItemType File -Path 'C:\\ProgramData\\Seed\\recovery\\recover'",
      shell: 'powershell-admin',
    },
  },
};
