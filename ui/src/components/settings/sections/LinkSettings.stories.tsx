import type { Meta, StoryObj } from '@storybook/react-vite';
import { useState } from 'react';
import type { CardSettings } from '../../../types/settings';
import { DEFAULT_CARD_SETTINGS } from '../../../types/settings';
import { LinkSettings } from './LinkSettings';
import { expandSections } from './storyPlay';

const meta = {
  title: 'Settings/LinkSettings',
  component: LinkSettings,
  play: expandSections,
} satisfies Meta<typeof LinkSettings>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    cardSettings: {} as never,
    updateCardSettings: () => {},
  },
  render: () => {
    const [cardSettings, setCardSettings] = useState<CardSettings>(DEFAULT_CARD_SETTINGS);
    return (
      <LinkSettings
        cardSettings={cardSettings}
        updateCardSettings={(updates) => setCardSettings((prev) => ({ ...prev, ...updates }))}
      />
    );
  },
};
