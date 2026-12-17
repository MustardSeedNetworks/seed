import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';
import type { LoginOutcome } from '../../hooks/useAuth';
import { cn, radius, spacing } from '../../styles/theme';
import { SetupWizard } from './SetupWizard';

// No-op function for story event handlers
const noop = (): void => {
  // intentionally empty
};

/**
 * SetupWizard guides users through initial system setup.
 *
 * Features:
 * - Setup token from a host file, proving the operator controls the host
 * - Admin password creation with validation
 * - Password visibility toggle
 * - Password confirmation requirement
 * - Automatic login after setup
 * - Error handling and feedback
 *
 * This story demonstrates the complete setup flow and various states.
 */
const meta: Meta<typeof SetupWizard> = {
  title: 'Setup/SetupWizard',
  component: SetupWizard,
  args: {
    status: {
      needsSetup: true,
      defaultUsername: 'admin',
      setupCodeStep: {
        file: '/var/lib/seed/setup/setup-code',
        command: 'sudo -u seed cat /var/lib/seed/setup/setup-code',
        shell: 'posix',
      },
      expiresAt: '2026-12-17T12:15:00Z',
    },
  },
  parameters: {
    layout: 'fullscreen',
  },
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof SetupWizard>;

/**
 * Initial setup wizard state: the operator creates their own password.
 */
export const Default: Story = {
  args: {
    onComplete: () => {
      // Handle setup completion
    },
    onLogin: async (_username: string, _password: string) => ({ status: 'ok' }) as const,
  },
};

/**
 * Validation error: password too short.
 * Shows error message when password is less than 8 characters.
 */
export const ValidationErrorTooShort: Story = {
  render: () => (
    <SetupWizard
      onComplete={() => {
        // Handle setup completion
      }}
      onLogin={async () => ({ status: 'ok' }) as const}
    />
  ),
};

/**
 * Validation error: passwords do not match.
 * Shows error when password confirmation doesn't match initial password.
 */
export const ValidationErrorMismatch: Story = {
  render: () => (
    <SetupWizard
      onComplete={() => {
        // Handle setup completion
      }}
      onLogin={async () => ({ status: 'ok' }) as const}
    />
  ),
  parameters: {
    docs: {
      description: {
        story:
          'Enter different values in password and confirm password fields to see the mismatch error.',
      },
    },
  },
};

/**
 * Setup submission in progress.
 * Shows loading state while password is being set on server.
 */
export const SubmittingSetup: Story = {
  render: () => (
    <SetupWizard
      onComplete={() => {
        // Handle setup completion
      }}
      onLogin={async () =>
        new Promise<LoginOutcome>((resolve) => {
          setTimeout(() => resolve({ status: 'ok' }), 3000);
        })
      }
    />
  ),
};

/**
 * Network error during setup.
 * Shows error message when API request fails.
 */
export const NetworkError: Story = {
  args: {
    onComplete: noop,
    onLogin: () => {
      throw new Error('Network error. Please try again.');
    },
  },
};

/**
 * Setup complete but login failed.
 * Shows scenario where password was set but automatic login didn't work.
 */
export const SetupCompleteLoginFailed: Story = {
  args: {
    onComplete: noop,
    onLogin: async () =>
      ({
        status: 'error',
        reason: 'unavailable',
        error: { message: 'The server did not respond.' },
      }) as const,
  },
};

/**
 * Password visibility toggled on.
 * Shows passwords in plain text when visibility toggle is enabled.
 */
export const PasswordVisible: Story = {
  render: () => (
    <SetupWizard
      onComplete={() => {
        // Handle setup completion
      }}
      onLogin={async () => ({ status: 'ok' }) as const}
    />
  ),
  parameters: {
    docs: {
      description: {
        story: 'Click the eye icon to toggle password visibility.',
      },
    },
  },
};

/**
 * Mobile viewport responsive layout.
 * Shows how the wizard adapts to smaller screens.
 */
export const MobileViewport: Story = {
  args: {
    onComplete: () => {
      // Handle setup completion
    },
    onLogin: async () => ({ status: 'ok' }) as const,
  },
  parameters: {
    viewport: {
      defaultViewport: 'mobile1',
    },
  },
};

/**
 * Tablet viewport responsive layout.
 * Shows how the wizard displays on tablet-sized screens.
 */
export const TabletViewport: Story = {
  args: {
    onComplete: () => {
      // Handle setup completion
    },
    onLogin: async () => ({ status: 'ok' }) as const,
  },
  parameters: {
    viewport: {
      defaultViewport: 'tablet',
    },
  },
};

/**
 * Interactive example: complete setup flow.
 * Demonstrates full user journey from password entry to completion.
 */
export const InteractiveSetupFlow: Story = {
  render: () => {
    const [setupComplete, setSetupComplete] = useState(false);

    if (setupComplete) {
      return (
        <div className="min-h-screen bg-surface-base flex items-center justify-center">
          <div className="text-center">
            <div
              className={cn(
                spacing.margin.bottom.content,
                radius.full,
                'w-16 h-16 mx-auto bg-status-success/20 flex items-center justify-center',
              )}
            >
              <svg
                className="w-8 h-8 text-status-success"
                fill="none"
                stroke="currentColor"
                viewBox="0 0 24 24"
                aria-hidden="true"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth={2}
                  d="M5 13l4 4L19 7"
                />
              </svg>
            </div>
            <h2 className={cn(spacing.margin.bottom.inline, 'heading-2')}>Setup Complete!</h2>
            <p className="body-small text-text-muted">You are now logged in.</p>
          </div>
        </div>
      );
    }

    return (
      <SetupWizard
        onComplete={() => setSetupComplete(true)}
        onLogin={async (_username: string, _password: string): Promise<{ status: 'ok' }> => {
          // Simulate API delay
          await new Promise((resolve) => setTimeout(resolve, 1000));
          return { status: 'ok' } as const;
        }}
      />
    );
  },
  parameters: {
    docs: {
      description: {
        story: 'Fill out the form and submit to see the complete setup flow with success state.',
      },
    },
  },
};
