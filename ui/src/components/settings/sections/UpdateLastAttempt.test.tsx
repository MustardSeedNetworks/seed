import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { UpdateLastAttempt } from './UpdateLastAttempt';

describe('UpdateLastAttempt', () => {
  it.each([
    ['under way', {}, 'is still under way', 'text-text-muted'],
    ['cut off', { cutShort: true }, 'run sudo seed update', 'text-status-error'],
    ['waiting', { waiting: true }, 'is waiting and goes on by itself', 'text-text-muted'],
  ])('tells an attempt that has not ended apart: %s', (_, state, text, color) => {
    render(
      <UpdateLastAttempt
        attempt={{
          at: '2026-12-22T03:10:00Z',
          outcome: 'unsettled',
          from: '0.300.0',
          to: '0.301.0',
          cutShort: false,
          waiting: false,
          ...state,
        }}
        undone={null}
        data-testid="attempt"
      />,
    );
    expect(screen.getByTestId('attempt')).toHaveTextContent(text);
    expect(screen.getByTestId('attempt')).toHaveClass(color);
  });

  it('says that a refused roll back did not run, and why', () => {
    render(
      <UpdateLastAttempt
        attempt={{
          at: '2026-12-22T03:10:00Z',
          outcome: 'rollback_refused',
          from: '0.300.0',
          error: 'a run started first; ask again',
          cutShort: false,
          waiting: false,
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
