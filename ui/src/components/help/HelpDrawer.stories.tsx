import type { Meta, StoryObj } from '@storybook/react-vite';
import { type JSX, useState } from 'react';
import { expect, fn, waitFor, within } from 'storybook/test';
import esHelp from '../../../../internal/i18n/locales/es/help.json' with { type: 'json' };
import i18n from '../../i18n';
import { expectTabStaysWithin, press, setViewport } from '../../test/storybook/keyboard';
import { HelpDrawer } from './HelpDrawer';

function WithOpener({ section }: { section?: string }): JSX.Element {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Open help
      </button>
      <HelpDrawer isOpen={open} onClose={() => setOpen(false)} section={section} />
    </>
  );
}

const meta = {
  title: 'Help/HelpDrawer',
  component: HelpDrawer,
  parameters: { layout: 'fullscreen' },
  args: { isOpen: true, onClose: fn(), section: 'network' },
} satisfies Meta<typeof HelpDrawer>;

export default meta;
type Story = StoryObj<typeof meta>;

const drawer = (): HTMLElement => within(document.body).getByTestId('help-drawer');

export const Open: Story = {};

/** The html element's colour-scheme is what paints native controls, from the theme class. */
export const ColorSchemeFollowsTheTheme: Story = {
  play: async () => {
    const root = document.documentElement;
    root.classList.add('dark');
    await expect(getComputedStyle(root).colorScheme).toBe('dark');
    root.classList.remove('dark');
    await expect(getComputedStyle(root).colorScheme).toBe('light');
  },
};

export const KeepsTabInsideAndHandsFocusBackOnEscape: Story = {
  render: () => <WithOpener />,
  play: async ({ canvasElement }) => {
    const trigger = within(canvasElement).getByRole('button', { name: 'Open help' });
    trigger.focus();
    await press('{Enter}');
    const dialog = await within(document.body).findByTestId('help-drawer');

    await expectTabStaysWithin(dialog);

    await press('{Escape}');
    await waitFor(() => expect(within(document.body).queryByTestId('help-drawer')).toBeNull());
    await expect(trigger).toHaveFocus();
  },
};

const spanishOnAPhone = (section: 'network' | 'security' | 'performance'): Story => ({
  args: { section },
  // Tells the ui-visual gate which language to wait for.
  parameters: { lang: 'es' },
  beforeEach: async () => {
    await i18n.changeLanguage('es');
    return () => i18n.changeLanguage('en');
  },
  play: async () => {
    await setViewport(390, 844);
    const content = within(drawer()).getByTestId('help-drawer-content');
    await expect(within(content).getAllByRole('heading')[0]).toHaveTextContent(
      esHelp.sections[section],
    );
    await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(window.innerWidth);
    // The drawer clips what overflows it, so the page's own width proves nothing.
    const body = content.closest('.overflow-y-auto');
    await expect(body?.scrollWidth ?? 0).toBeLessThanOrEqual(body?.clientWidth ?? 0);
  },
});

export const SpanishNetworkFitsAPhone = spanishOnAPhone('network');
export const SpanishSecurityFitsAPhone = spanishOnAPhone('security');
export const SpanishPerformanceFitsAPhone = spanishOnAPhone('performance');

const scrollsByKeyboard = (width: number): Story => ({
  play: async () => {
    await setViewport(width, 700);
    const back = within(drawer()).getByTestId('help-return-to-select');
    for (let tabs = 0; tabs < 100 && document.activeElement !== back; tabs++) {
      await press('{Tab}');
    }
    await expect(back).toHaveFocus();

    // The drawer body scrolls, not the content block inside it.
    const body = within(drawer()).getByTestId('help-drawer-content').closest('.overflow-y-auto');
    await press('{PageDown}');
    await waitFor(() => expect(body?.scrollTop ?? 0).toBeGreaterThan(0));

    await press('{Enter}');
    await expect(within(drawer()).getByTestId('help-section-select')).toHaveFocus();
  },
});

export const ScrollsByKeyboardOnDesktop = scrollsByKeyboard(1440);
export const ScrollsByKeyboardOnAPhone = scrollsByKeyboard(390);
