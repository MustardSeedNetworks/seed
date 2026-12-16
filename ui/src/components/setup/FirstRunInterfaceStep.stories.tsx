import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, waitFor, within } from 'storybook/test';
import { FirstRunInterfaceStep } from './FirstRunInterfaceStep';

/**
 * First-run setup's interface approval (D-SEED-128): the new administrator
 * approves the interface Seed uses, since a fresh install approves nothing.
 */
const meta: Meta<typeof FirstRunInterfaceStep> = {
  title: 'Setup/FirstRunInterfaceStep',
  component: FirstRunInterfaceStep,
  parameters: { layout: 'fullscreen' },
  tags: ['autodocs'],
};

export default meta;
type Story = StoryObj<typeof FirstRunInterfaceStep>;

/** As an administrator first sees it: the interface Seed uses, chosen. */
export const Asked: Story = {
  args: { onDone: () => undefined },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await waitFor(() => expect(canvas.getByTestId('setup-interface-approve')).toBeEnabled());
    await expect(canvas.getByTestId('setup-interface-skip')).toBeVisible();
  },
};
