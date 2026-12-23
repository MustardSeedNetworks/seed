import type { Meta, StoryObj } from '@storybook/react-vite';
import { EthernetPort } from 'lucide-react';
import type { JSX } from 'react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { useNavGroups } from '../navGroups';
import { StoryRouter } from '../test/StoryRouter';
import { press, setViewport } from '../test/storybook/keyboard';
import { type SidebarFooterConfig, SidebarLayout } from './Sidebar';

const footer: SidebarFooterConfig = {
  help: { label: 'Open help', onClick: fn() },
  settings: { label: 'Open settings', onClick: fn() },
  theme: { label: 'Switch to light mode', onClick: fn(), isDark: true },
  signOut: { label: 'Sign out', onClick: fn() },
  productSlot: {
    label: 'Interface',
    value: 'Ethernet',
    icon: <EthernetPort />,
    options: [
      { value: 'eth0', label: 'Ethernet · eth0' },
      { value: 'wifi', label: 'Wi-Fi' },
    ],
    selected: 'eth0',
    onSelect: fn(),
    'data-testid': 'rail-product-slot',
  },
};

function Shell(): JSX.Element {
  const groups = useNavGroups();
  return (
    <StoryRouter>
      <SidebarLayout groups={groups} footer={footer}>
        <p>Page</p>
      </SidebarLayout>
    </StoryRouter>
  );
}

const meta = {
  title: 'UI/SidebarLayout',
  component: Shell,
  parameters: { layout: 'fullscreen', seedProfile: false },
} satisfies Meta<typeof Shell>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * The phone drawer is translated off-canvas, so counting DOM nodes would count
 * a mark nobody sees: the count is over marks whose box meets the viewport.
 */
function onScreenMarks(): number {
  return Array.from(document.querySelectorAll('[data-testid="product-mark"]')).filter((mark) => {
    const box = mark.getBoundingClientRect();
    return (
      box.width > 0 &&
      box.height > 0 &&
      box.left < window.innerWidth &&
      box.right > 0 &&
      box.top < window.innerHeight &&
      box.bottom > 0
    );
  }).length;
}

const visible = (testId: string): HTMLElement => {
  const found = Array.from(
    document.querySelectorAll<HTMLElement>(`[data-testid="${testId}"]`),
  ).find((element) => element.getBoundingClientRect().width > 0);
  if (!found) throw new Error(`no visible ${testId}`);
  return found;
};

/** One product mark per screen (owner 2026-09-15): the rail's, not the top bar's too. */
export const DesktopShowsOneProductMark: Story = {
  play: async () => {
    await setViewport(1440, 900);
    await expect(onScreenMarks()).toBe(1);
  },
};

export const PhoneShowsOneProductMark: Story = {
  play: async () => {
    await setViewport(390, 844);
    await expect(onScreenMarks()).toBe(1);
  },
};

/** The collapsed rail is 64px wide; a menu that opened over it would hide the controls it hangs off. */
export const CollapsedRailOpensItsMenuBesideIt: Story = {
  // The collapsed state is persisted, and would otherwise reach the next story.
  beforeEach: () => () => localStorage.removeItem('seed-sidebar-collapsed'),
  play: async () => {
    await setViewport(1440, 900);
    await userEvent.click(visible('rail-collapse'));
    await userEvent.click(visible('rail-product-slot'));

    const item = document.querySelector<HTMLElement>('[role="menuitemradio"]');
    await expect(item).not.toBeNull();
    await expect(item?.getBoundingClientRect().left ?? -1).toBeGreaterThanOrEqual(64);
  },
};

/** A collapsed rail names its buttons only in a bubble, and Escape closes the bubble without more. */
export const CollapsedRailBubbleClosesOnEscape: Story = {
  beforeEach: () => () => localStorage.removeItem('seed-sidebar-collapsed'),
  play: async () => {
    await setViewport(1440, 900);
    await userEvent.click(visible('rail-collapse'));
    const help = visible('rail-help');
    await expect(help).toHaveAccessibleName('Open help');

    help.focus();
    await expect(await within(document.body).findByRole('tooltip')).toBeVisible();
    await press('{Escape}');
    await expect(within(document.body).queryByRole('tooltip')).toBeNull();
  },
};
