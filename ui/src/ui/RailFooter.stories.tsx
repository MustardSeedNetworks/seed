import { RailFooter } from '@mustardseednetworks/ui-shared/RailFooter';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, fn, userEvent, within } from 'storybook/test';
import msnLogo from '../assets/msn-logo.svg';

const meta = {
  title: 'UI/RailFooter',
  component: RailFooter,
  decorators: [
    (Story) => (
      <div className="w-56 border-r border-hairline bg-surface-raised">
        <Story />
      </div>
    ),
  ],
  args: {
    collapsed: false,
    variant: 'rail',
    help: { label: 'Help', onClick: fn() },
    settings: { label: 'Settings', onClick: fn() },
    theme: { label: 'Switch to light mode', onClick: fn(), isDark: true },
    signOut: { label: 'Logout', onClick: fn() },
    mark: { src: msnLogo, name: 'Mustard Seed Networks' },
    collapse: { collapseLabel: 'Collapse sidebar', expandLabel: 'Expand sidebar', onToggle: fn() },
  },
} satisfies Meta<typeof RailFooter>;

export default meta;

type Story = StoryObj<typeof meta>;

/** The rail draws what an earlier page load heard, so a story starts with that. */
const heard = (...siblings: { product: string; displayName: string; port: number }[]) => {
  const answer = { siblings: siblings.map((s) => ({ ...s, version: 'v1.0.0' })) };
  return {
    args: { apps: { label: 'Mustard Seed apps', load: () => Promise.resolve(answer) } },
    beforeEach: () => {
      localStorage.setItem('msn-fleet-siblings', JSON.stringify(answer));
      return () => localStorage.removeItem('msn-fleet-siblings');
    },
  } satisfies Partial<Story>;
};
const STEM = { product: 'stem', displayName: 'Stem', port: 8444 };

export const AppSwitcherOpen: Story = {
  ...heard(STEM, { product: 'niac', displayName: 'NIAC', port: 8445 }),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByTestId('rail-apps'));
    await expect(await canvas.findByTestId('rail-apps-stem')).toBeVisible();
  },
};

/** All five actions in the 224px rail, each at least 40px wide, with the same space on both sides. */
export const FiveActions: Story = {
  ...heard(STEM),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByTestId('rail-apps');
    const footer = canvas.getByTestId('rail-footer').getBoundingClientRect();
    const buttons = ['rail-apps', 'rail-help', 'rail-settings', 'rail-theme', 'rail-sign-out'].map(
      (id) => canvas.getByTestId(id).getBoundingClientRect(),
    );
    const before = (buttons[0]?.left ?? 0) - footer.left;
    const after = footer.right - (buttons[4]?.right ?? 0);
    await expect(before).toBeGreaterThan(0);
    await expect(Math.abs(before - after)).toBeLessThanOrEqual(1);
    for (const button of buttons) await expect(button.width).toBeGreaterThanOrEqual(40);
  },
};
