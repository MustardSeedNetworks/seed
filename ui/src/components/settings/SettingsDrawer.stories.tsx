/**
 * SettingsDrawer Storybook Stories
 *
 * Demonstrates the master settings drawer component containing all settings sections.
 * Shows drawer behavior, section organization, and responsive layouts.
 *
 * Variants:
 * - Closed: Drawer is hidden
 * - Open: Drawer is visible with all sections
 * - Mobile viewport: Full-screen drawer on small screens
 * - Desktop viewport: Side drawer on larger screens
 *
 * Note: SettingsProvider and I18nextProvider are provided by global decorators
 * in .storybook/preview.tsx. For individual section testing, see section-specific stories.
 */

import { Button } from '@mustardseednetworks/ui-shared/Button';
import type { Decorator, Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';
import { expect, waitFor, within } from 'storybook/test';
import { cn, radius, spacing } from '../../styles/theme';
import { expectTabStaysWithin, press } from '../../test/storybook/keyboard';
import { atViewport } from '../../test/storybook/layout';
import { SettingsDrawer } from './SettingsDrawer';

const meta: Meta<typeof SettingsDrawer> = {
  title: 'Settings/SettingsDrawer',
  component: SettingsDrawer,
  parameters: {
    layout: 'fullscreen',
    docs: {
      description: {
        component:
          'Master settings drawer containing all configuration sections: Network, WiFi, DNS, Health Checks, Performance, Discovery, SNMP, Thresholds, and Appearance. Provides comprehensive application configuration with auto-save, validation, and responsive design.',
      },
    },
  },
  tags: ['autodocs'],
  argTypes: {
    isOpen: {
      control: 'boolean',
      description: 'Whether drawer is open',
    },
    version: {
      control: 'text',
      description: 'Application version string',
    },
  },
  decorators: [
    (Story: Parameters<Decorator>[0]) => (
      <div className="h-screen bg-surface-base">
        <Story />
      </div>
    ),
  ],
};

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * Drawer open - all sections visible
 */
export const Open: Story = {
  args: {
    currentInterface: 'eth0',
    isOpen: true,
    onClose: () => {
      // intentionally empty - story placeholder callback
    },
    version: '1.0.0',
  },
};

/** Tab never leaves the open drawer; Escape closes it and returns focus to the control that opened it. */
export const KeepsTabInsideAndHandsFocusBackOnEscape: Story = {
  render: function keyboardStory() {
    const [isOpen, setIsOpen] = useState(false);

    return (
      <div className={cn('h-screen bg-surface-base', spacing.pad.default)}>
        <Button onClick={() => setIsOpen(true)}>Open Settings</Button>
        <SettingsDrawer
          currentInterface="eth0"
          onManageProfiles={() => undefined}
          isOpen={isOpen}
          onClose={() => setIsOpen(false)}
          version="1.0.0"
        />
      </div>
    );
  },
  play: async ({ canvasElement }) => {
    const trigger = within(canvasElement).getByRole('button', { name: 'Open Settings' });
    trigger.focus();
    await press('{Enter}');
    const drawer = await within(document.body).findByTestId('settings-drawer');

    await expectTabStaysWithin(drawer);

    await press('{Escape}');
    await waitFor(() => expect(within(document.body).queryByTestId('settings-drawer')).toBeNull());
    await expect(trigger).toHaveFocus();
  },
};

/** The drawer takes the whole screen on a phone. */
export const AtPhoneWidth: Story = {
  ...Open,
  ...atViewport(390, 844),
};

/**
 * With sample content behind drawer
 */
export const WithContent: Story = {
  render: function contentStory() {
    const [isOpen, setIsOpen] = useState(true);

    return (
      <div className="h-screen bg-surface-base">
        {/* Sample page content */}
        <div className={spacing.pad.xl}>
          <h1 className={cn('heading-1', spacing.margin.bottom.content)}>Network Dashboard</h1>
          <div className={cn('grid grid-cols-3', spacing.gap.comfortable)}>
            <div className={cn(spacing.pad.lg, 'bg-surface-raised', radius.lg)}>
              <h2 className={cn('heading-3', spacing.margin.bottom.inline)}>Network Status</h2>
              <p className="body-small text-text-muted">Connected</p>
            </div>
            <div className={cn(spacing.pad.lg, 'bg-surface-raised', radius.lg)}>
              <h2 className={cn('heading-3', spacing.margin.bottom.inline)}>Speed Test</h2>
              <p className="body-small text-text-muted">150 Mbps</p>
            </div>
            <div className={cn(spacing.pad.lg, 'bg-surface-raised', radius.lg)}>
              <h2 className={cn('heading-3', spacing.margin.bottom.inline)}>Devices</h2>
              <p className="body-small text-text-muted">12 found</p>
            </div>
          </div>
          <Button
            variant="primary"
            onClick={() => setIsOpen(true)}
            className={spacing.margin.top.content}
          >
            Open Settings
          </Button>
        </div>
        <SettingsDrawer
          currentInterface="eth0"
          onManageProfiles={() => undefined}
          isOpen={isOpen}
          onClose={() => setIsOpen(false)}
          version="1.0.0"
        />
      </div>
    );
  },
};
