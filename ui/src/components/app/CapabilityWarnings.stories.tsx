import type { Meta, StoryObj } from '@storybook/react-vite';
import { HttpResponse, http } from 'msw';
import { expect, waitFor } from 'storybook/test';
import type { Capabilities } from '../../hooks/useCapabilities';
import { CapabilityWarnings } from './CapabilityWarnings';

const meta = {
  title: 'App/CapabilityWarnings',
  component: CapabilityWarnings,
} satisfies Meta<typeof CapabilityWarnings>;

export default meta;

type Story = StoryObj<typeof meta>;

const okCaps: Capabilities = { icmpAvailable: true, cableDiagnostics: true };
const missingCaps: Capabilities = { icmpAvailable: false, cableDiagnostics: true };

export const Healthy: Story = {
  args: {
    capabilities: okCaps,
  },
};

export const MissingIcmp: Story = {
  args: {
    capabilities: missingCaps,
  },
};

let statusReads = 0;

/** Fails when the stories run without the React Compiler, which the app ships with. */
export const ReadsTheStatusOnce: Story = {
  args: {
    capabilities: missingCaps,
  },
  parameters: {
    msw: [
      http.get('*/api/v1/status', () => {
        statusReads += 1;
        return HttpResponse.json({ status: 'ok', capabilities: [] });
      }),
    ],
  },
  beforeEach: () => {
    statusReads = 0;
  },
  play: async () => {
    await waitFor(() => expect(statusReads).toBeGreaterThan(0));
    await new Promise((resolve) => setTimeout(resolve, 200));
    await expect(statusReads).toBe(1);
  },
};
