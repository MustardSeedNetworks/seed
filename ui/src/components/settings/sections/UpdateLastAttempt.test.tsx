import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { UpdateLastAttempt } from './UpdateLastAttempt';

describe('UpdateLastAttempt', () => {
  it.each([
    [false, 'is still under way', 'text-text-muted'],
    [true, 'run sudo seed update', 'text-status-error'],
  ])(
    'tells an attempt under way from one that was cut off (cutShort %s)',
    (cutShort, text, color) => {
      render(
        <UpdateLastAttempt
          attempt={{
            at: '2026-12-22T03:10:00Z',
            outcome: 'unsettled',
            from: '0.300.0',
            to: '0.301.0',
            cutShort,
          }}
          undone={null}
          data-testid="attempt"
        />,
      );
      expect(screen.getByTestId('attempt')).toHaveTextContent(text);
      expect(screen.getByTestId('attempt')).toHaveClass(color);
    },
  );

  it('says that a refused roll back did not run, and why', () => {
    render(
      <UpdateLastAttempt
        attempt={{
          at: '2026-12-22T03:10:00Z',
          outcome: 'rollback_refused',
          from: '0.300.0',
          error: 'a run started first; ask again',
          cutShort: false,
        }}
        undone={null}
        data-testid="attempt"
      />,
    );
    expect(screen.getByTestId('attempt')).toHaveTextContent(
      /the roll back did not run.*a run started first; ask again/,
    );
    expect(screen.getByTestId('attempt')).toHaveClass('text-status-error');
  });
});
