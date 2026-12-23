import type { Decorator, Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';
import { AppearanceSettings } from './AppearanceSettings';
import { expandSections } from './storyPlay';

const noop = (): void => {
  // intentionally empty - story placeholder callback
};

const meta: Meta<typeof AppearanceSettings> = {
  title: 'Settings/AppearanceSettings',
  component: AppearanceSettings,
  parameters: { layout: 'centered' },
  tags: ['autodocs'],
  args: { setTheme: noop, unitSystem: 'sae', setUnitSystem: noop },
  decorators: [
    (Story: Parameters<Decorator>[0]) => (
      <div className="w-[400px] max-w-[calc(100vw-4rem)]">
        <Story />
      </div>
    ),
  ],
  play: expandSections,
};

export default meta;
type Story = StoryObj<typeof meta>;

export const LightTheme: Story = { args: { theme: 'light' } };

export const DarkTheme: Story = { args: { theme: 'dark' } };

/** Follows the operating system. */
export const SystemTheme: Story = { args: { theme: 'system' } };

export const Interactive: Story = {
  args: { theme: 'light' },
  render: function interactiveStory(args) {
    const [theme, setTheme] = useState(args.theme);
    return <AppearanceSettings {...args} theme={theme} setTheme={setTheme} />;
  },
};
