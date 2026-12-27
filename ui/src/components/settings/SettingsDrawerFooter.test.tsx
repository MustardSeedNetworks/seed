import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import '../../i18n';
import { SettingsDrawerFooter } from './SettingsDrawerFooter';

const role = vi.hoisted(() => ({
  isAdmin: true,
  loading: false,
  error: null as string | null,
}));
vi.mock('../../contexts/RoleContext', () => ({ useRole: () => role }));

const footer = (
  <SettingsDrawerFooter
    version="1.0.0"
    fetchLogPreview={vi.fn()}
    logLoading={false}
    logError={null}
    logPreview={['a line of the log']}
  />
);

beforeEach(() => {
  role.isAdmin = true;
  role.error = null;
});

describe('SettingsDrawerFooter — the service log', () => {
  it('takes a loaded log off the screen when the user is no administrator any more', () => {
    const { rerender } = render(footer);
    expect(screen.getByText('a line of the log')).toBeVisible();

    role.isAdmin = false;
    rerender(<div>{footer}</div>);
    expect(screen.queryByText('a line of the log')).not.toBeInTheDocument();
    expect(screen.getByTestId('settings-logs-admin-only')).toBeVisible();
  });

  it('shows the error, not a rule, when the role could not be read', () => {
    role.isAdmin = false;
    role.error = 'Failed to load current user';
    render(footer);

    expect(screen.getByTestId('settings-logs-admin-only')).toHaveTextContent(
      'Failed to load current user',
    );
  });
});

describe('SettingsDrawerFooter — About', () => {
  it('links to the licenses of the software built in, in a tab of its own', () => {
    render(footer);
    const link = screen.getByTestId('settings-built-in-licenses');
    expect(link).toHaveAttribute('href', '/licenses.txt');
    expect(link).toHaveAttribute('target', '_blank');
  });
});
