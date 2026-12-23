import type { Decorator, Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, waitFor, within } from 'storybook/test';
import { useTestRunSignal, useTestRunStore } from '../../stores/testRunStore';
import { cn, spacing } from '../../styles/theme';
import { onTouchScreen } from '../../test/storybook/keyboard';
import { atViewport } from '../../test/storybook/layout';
import { Fab } from './Fab';

/**
 * The Floating Action Button (FAB) provides quick access to running all diagnostic tests.
 * It's positioned in the bottom-right corner and shows a loading spinner during execution.
 */
const meta: Meta<typeof Fab> = {
  title: 'UI/FAB',
  component: Fab,
  parameters: {
    layout: 'fullscreen',
  },
  tags: ['autodocs'],
  decorators: [
    (Story: Parameters<Decorator>[0]) => (
      <div className="relative h-96 bg-surface-base">
        <div className={cn(spacing.pad.default)}>
          <p className="text-text-secondary">
            The FAB is fixed in the bottom-right corner. Click to trigger tests.
          </p>
        </div>
        <Story />
      </div>
    ),
  ],
};

export default meta;
type Story = StoryObj<typeof Fab>;

export const Default: Story = {};

/** A run is under way until its last test reports. */
export const Running: Story = {
  beforeEach: () => () => useTestRunStore.getState().reportComplete('speedtest'),
  render: function RunningFab() {
    useTestRunSignal((): void => useTestRunStore.getState().awaitTests(['speedtest']));
    return <Fab />;
  },
  play: async ({ canvasElement }) => {
    const run = within(canvasElement).getByTestId('fab-run-all-tests');
    await userEvent.click(run);
    await waitFor(() => expect(run).toHaveAttribute('data-running', 'true'));
  },
};

export const CustomPosition: Story = {
  args: {
    className: 'bottom-20 right-20',
  },
  parameters: {
    docs: {
      description: {
        story: 'The FAB position can be customized via className prop.',
      },
    },
  },
};

/**
 * On a phone the run control lives in the page header as a labelled button: a
 * bottom-right FAB covered the status band's figures at any offset (#2646). The
 * label is what a touch user reads, which a hover tooltip cannot give them, and
 * the control sits in the flow so it cannot cover what it refreshes.
 */
export const InlineAtPhoneWidth: Story = {
  ...atViewport(390, 844),
  args: { variant: 'inline' },
  play: async ({ canvasElement }) => {
    const run = within(canvasElement).getByRole('button', { name: /run all tests/i });
    await expect(run).toBeVisible();
    await expect(run).toHaveTextContent(/run all tests/i);
    expect(getComputedStyle(run).position, 'the inline control is out of the flow').toBe('static');
    expect(
      run.getBoundingClientRect().right,
      'the control reaches past the screen',
    ).toBeLessThanOrEqual(window.innerWidth);
    await onTouchScreen(async () => {
      const { width, height } = run.getBoundingClientRect();
      expect(Math.min(width, height), 'the touch target is too small').toBeGreaterThanOrEqual(44);
    });
  },
};
