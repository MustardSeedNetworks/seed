import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, within } from 'storybook/test';
import { press } from '../../test/storybook/keyboard';
import { HealthCheckTimingBar } from './HealthCheckTimingBar';

const meta = {
  title: 'Cards/HealthCheckTimingBar',
  component: HealthCheckTimingBar,
  parameters: { layout: 'centered' },
  args: {
    result: {
      name: 'Timing fixture',
      success: true,
      latency: 150,
      dnsLatency: 10,
      tcpConnect: 20,
      tlsLatency: 30,
      ttfbLatency: 40,
      status: 200,
    },
  },
} satisfies Meta<typeof HealthCheckTimingBar>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * Each phase is a button in the legend: Tab reaches it, its explanation is the
 * button's description, and Escape dismisses the bubble without moving focus.
 */
export const PhasesAreReachedDescribedAndDismissedFromTheKeyboard: Story = {
  play: async ({ canvasElement }) => {
    const segments = within(canvasElement).getAllByTestId('http-timing-segment');
    await expect(segments).toHaveLength(5);

    for (const segment of segments) {
      await press('{Tab}');
      await expect(segment).toHaveFocus();
      const tooltip = await within(document.body).findByRole('tooltip');
      await expect(segment).toHaveAccessibleDescription(tooltip.textContent ?? '');
      await expect(tooltip.textContent).not.toBe('');

      await press('{Escape}');
      await expect(within(document.body).queryByRole('tooltip')).toBeNull();
      await expect(segment).toHaveFocus();
    }
  },
};
