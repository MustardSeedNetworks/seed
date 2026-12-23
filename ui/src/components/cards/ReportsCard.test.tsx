import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ReportInfo } from '../../types/generated/reports-response';
import { ReportsCard } from './ReportsCard';

const failed: ReportInfo = {
  id: 'rep-9',
  name: 'Executive',
  format: 'pdf',
  status: 'failed',
  error: 'aggregation failed: no metrics in range. Widen the time range.',
} as ReportInfo;

describe('ReportsCard waiting report', () => {
  it('says in words that it waits, and offers no delete yet', () => {
    render(
      <ReportsCard reports={[{ ...failed, status: 'pending', error: '' }]} onDelete={vi.fn()} />,
    );
    expect(screen.getByTestId('report-row')).toHaveTextContent('Waiting for the report before it');
    expect(screen.queryByTestId('report-delete-rep-9')).toBeNull();
  });
});

describe('ReportsCard failures', () => {
  it('keeps a failed report error in the list', () => {
    render(<ReportsCard reports={[failed]} />);
    expect(screen.getByTestId('report-failed-rep-9')).toHaveTextContent('Widen the time range.');
  });

  it('shows the message, next step and request id of a failed action', () => {
    const actionError = { message: 'M', hint: 'H', requestId: 'R' };
    const view = render(<ReportsCard reports={[]} actionError={actionError} />);
    const shown = screen.getByTestId('report-action-error');
    expect(shown).toHaveTextContent('M');
    expect(shown).toHaveTextContent('H');
    expect(shown).toHaveTextContent('R');

    view.rerender(<ReportsCard reports={[]} actionError={actionError} />);
    expect(screen.getByTestId('report-action-error')).toBeInTheDocument();

    view.rerender(<ReportsCard reports={[]} actionError={null} />);
    expect(screen.queryByTestId('report-action-error')).toBeNull();
  });
});
