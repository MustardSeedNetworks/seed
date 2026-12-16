/**
 * FirstRunInterfaceStep.failures.test.tsx: a refused approval explains
 * itself, including the exact command when this install cannot record it.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { FirstRunInterfaceStep } from './FirstRunInterfaceStep';

const COMMAND = 'sudo seed interface approve eth1';

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api')>();
  return {
    ...actual,
    api: {
      get: async (): Promise<unknown> => ({
        currentInterface: 'eth1',
        currentType: 'ethernet',
        ethernet: [{ name: 'eth1', approved: false }],
        wifi: [],
      }),
      post: async (): Promise<unknown> => {
        throw new actual.ApiError(
          403,
          {
            code: 'permission_denied',
            message: 'This Seed cannot record interface approvals itself.',
            hint: `Run \`${COMMAND}\` on this host.`,
            requestId: 'R',
          },
          null,
        );
      },
    },
  };
});

describe('FirstRunInterfaceStep — refused approval', () => {
  it('shows the reason and the exact command, and stays on the step', async () => {
    const onDone = vi.fn();
    const user = userEvent.setup();
    render(<FirstRunInterfaceStep onDone={onDone} />);

    await user.click(await screen.findByTestId('setup-interface-approve'));

    const box = await screen.findByTestId('setup-interface-action-error');
    expect(box).toHaveTextContent('cannot record interface approvals');
    expect(box).toHaveTextContent(COMMAND);
    expect(box).toHaveTextContent('R');
    expect(onDone).not.toHaveBeenCalled();
    expect(screen.getByTestId('setup-interface-skip')).toBeEnabled();
  });
});
