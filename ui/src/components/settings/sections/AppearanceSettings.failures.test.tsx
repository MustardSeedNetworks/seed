/**
 * AppearanceSettings.failures.test.tsx — a language that fails to load says so.
 */
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, it, vi } from 'vitest';
import i18n from '../../../i18n';
import { AppearanceSettings } from './AppearanceSettings';

vi.mock('../../../contexts/RoleContext', () => ({ useRole: () => ({ canWrite: true }) }));

afterEach(() => {
  vi.restoreAllMocks();
});

describe('AppearanceSettings — language failure', () => {
  it('shows what failed and what to do next', async () => {
    vi.spyOn(i18n, 'changeLanguage').mockRejectedValue(new Error('bundle 404'));
    render(
      <AppearanceSettings
        theme="system"
        setTheme={vi.fn()}
        isDark={false}
        unitSystem="sae"
        setUnitSystem={vi.fn()}
      />,
    );
    await userEvent.click(screen.getByRole('button', { name: /appearance/i }));
    await userEvent.selectOptions(await screen.findByLabelText('Language'), 'es');

    const box = await screen.findByTestId('language-action-error');
    expect(box).toHaveTextContent('The language could not be changed.');
    expect(box).toHaveTextContent('pick the language again');
  });
});
