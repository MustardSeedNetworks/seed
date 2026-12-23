import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import i18next from 'i18next';
import { afterEach, describe, expect, it, vi } from 'vitest';
import enHelp from '../../../../internal/i18n/locales/en/help.json' with { type: 'json' };
import esHelp from '../../../../internal/i18n/locales/es/help.json' with { type: 'json' };
import { must } from '../../test/must';
import { HelpDrawer } from './HelpDrawer';
import { helpSections } from './helpSections';

const content = (): HTMLElement => screen.getByTestId('help-drawer-content');
const firstHeading = (): string =>
  must(within(content()).getAllByRole('heading')[0], 'first heading').textContent ?? '';

afterEach(async () => {
  cleanup();
  await i18next.changeLanguage('en');
});

describe('HelpDrawer — the dialog', () => {
  it('is a modal dialog listing every section in its contents selector', () => {
    render(<HelpDrawer isOpen={true} onClose={() => {}} />);

    const drawer = screen.getByTestId('help-drawer');
    expect(drawer).toHaveAttribute('role', 'dialog');
    expect(drawer).toHaveAttribute('aria-modal', 'true');
    expect(within(screen.getByTestId('help-section-select')).getAllByRole('option')).toHaveLength(
      helpSections.length,
    );
  });

  it('closes from its close button, Escape and the scrim', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<HelpDrawer isOpen={true} onClose={onClose} />);

    await user.click(screen.getByTestId('help-drawer-close'));
    expect(onClose).toHaveBeenCalledTimes(1);
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalledTimes(2);
    await user.click(screen.getByTestId('help-drawer-scrim'));
    expect(onClose).toHaveBeenCalledTimes(3);
  });

  it('swaps the content pane when another section is chosen', async () => {
    const user = userEvent.setup();
    render(<HelpDrawer isOpen={true} onClose={() => {}} section="network" />);
    const before = content().textContent;

    await user.selectOptions(screen.getByTestId('help-section-select'), 'glossary');

    expect(screen.getByTestId('help-drawer')).toBeVisible();
    expect(content().textContent).not.toBe(before);
  });

  it('narrows the contents list to the sections a search matches', async () => {
    const user = userEvent.setup();
    render(<HelpDrawer isOpen={true} onClose={() => {}} />);
    const options = (): number =>
      within(screen.getByTestId('help-section-select')).getAllByRole('option').length;
    const all = options();

    await user.type(
      screen.getByPlaceholderText(enHelp.modal.searchPlaceholder),
      'wifi troubleshooting',
    );

    expect(options()).toBeGreaterThan(0);
    expect(options()).toBeLessThan(all);
  });

  it('renders a heading and real prose, not an empty pane', () => {
    render(<HelpDrawer isOpen={true} onClose={() => {}} section="network" />);

    expect(firstHeading().trim()).not.toBe('');
    expect((content().textContent ?? '').trim().length).toBeGreaterThan(100);
    expect(content().querySelectorAll('p').length).toBeGreaterThan(0);
  });

  it('moves focus from the return link to the section selector', async () => {
    const user = userEvent.setup();
    render(<HelpDrawer isOpen={true} onClose={() => {}} />);

    screen.getByTestId('help-return-to-select').focus();
    await user.keyboard('{Enter}');

    expect(screen.getByTestId('help-section-select')).toHaveFocus();
  });
});

describe('HelpDrawer — Spanish', () => {
  it.each(Object.entries(esHelp.sections))(
    'renders the %s section with a Spanish title and no raw keys',
    async (section, title) => {
      await i18next.changeLanguage('es');
      render(<HelpDrawer isOpen={true} onClose={() => {}} section={section} />);

      expect(firstHeading()).toBe(title);
      expect((content().textContent ?? '').length).toBeGreaterThan(100);
      expect(content()).not.toHaveTextContent(/content\.[a-z]+|cards:|pages:|common:/);
    },
  );

  it('never doubles the version prefix', async () => {
    await i18next.changeLanguage('es');
    render(<HelpDrawer isOpen={true} onClose={() => {}} version="v1.2.3" />);

    expect(screen.getByTestId('help-drawer')).not.toHaveTextContent(/vv\d/);
  });
});
