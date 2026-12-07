/**
 * FirstRunSnmpStep.failures.test.tsx — a refused credential save explains itself.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { FirstRunSnmpStep } from './FirstRunSnmpStep';

vi.mock('../../api', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api')>();
  return {
    ...actual,
    api: {
      post: async (): Promise<unknown> => {
        throw new actual.ApiError(
          422,
          { code: 'precondition', message: 'M', hint: 'H', requestId: 'R' },
          null,
        );
      },
    },
  };
});

describe('FirstRunSnmpStep — refused save', () => {
  it('shows the message, hint and request id until the community changes', async () => {
    const onDone = vi.fn();
    render(<FirstRunSnmpStep onDone={onDone} />);

    const field = screen.getByLabelText(/community/i);
    await userEvent.type(field, 'secret');
    await userEvent.click(screen.getByRole('button', { name: /save|continue/i }));

    const box = await screen.findByTestId('setup-snmp-action-error');
    expect(box).toHaveTextContent('M');
    expect(box).toHaveTextContent('H');
    expect(box).toHaveTextContent('R');
    expect(onDone).not.toHaveBeenCalled();

    await userEvent.type(field, 'x');
    expect(screen.queryByTestId('setup-snmp-action-error')).not.toBeInTheDocument();
  });
});
