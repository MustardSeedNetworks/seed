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

export const AppSwitcherOpen: Story = {
  args: {
    apps: {
      label: 'Mustard Seed apps',
      load: () =>
        Promise.resolve({
          siblings: [
            { product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' },
            { product: 'niac', displayName: 'NIAC', port: 8445, version: 'v1.0.0' },
          ],
        }),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByTestId('rail-apps'));
    await expect(await canvas.findByTestId('rail-apps-stem')).toBeVisible();
  },
};

/** All five actions in the 224px rail: Sign out stays inside its padding. */
export const FiveActions: Story = {
  args: {
    apps: {
      label: 'Mustard Seed apps',
      load: () =>
        Promise.resolve({
          siblings: [{ product: 'stem', displayName: 'Stem', port: 8444, version: 'v1.0.0' }],
        }),
    },
  },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await canvas.findByTestId('rail-apps');
    const footer = canvas.getByTestId('rail-footer').getBoundingClientRect();
    const last = canvas.getByTestId('rail-sign-out').getBoundingClientRect();
    await expect(last.right).toBeLessThanOrEqual(footer.right - 12 + 0.5);
  },
};
