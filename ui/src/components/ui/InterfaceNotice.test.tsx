import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { InterfaceNotice } from './InterfaceNotice';

describe('InterfaceNotice', () => {
  it('shows the accepted switch caveat with its next step', () => {
    render(
      <InterfaceNotice
        warning={{ message: 'eth1 has no link', hint: 'Plug in a cable.' }}
        error={null}
      />,
    );
    const warning = screen.getByTestId('interface-warning');
    expect(warning).toHaveTextContent('eth1 has no link');
    expect(warning).toHaveTextContent('Plug in a cable.');
    expect(screen.queryByTestId('interface-action-error')).toBeNull();
  });

  it('shows a refused switch with message, hint and request id', () => {
    render(
      <InterfaceNotice
        warning={null}
        error={{ message: 'M', hint: 'H', requestId: 'R', code: 'precondition' }}
      />,
    );
    const failure = screen.getByTestId('interface-action-error');
    expect(failure).toHaveTextContent('M');
    expect(failure).toHaveTextContent('H');
    expect(failure).toHaveTextContent('R');
    expect(screen.queryByTestId('interface-warning')).toBeNull();
  });
});
