import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import { BONJOUR } from '../../test/cardTableFixtures';
import { atViewport, ShellFrame } from '../../test/storybook/layout';
import { CardGrid } from '../../ui/CardGrid';
import { BonjourCard } from './BonjourCard';

const meta = {
  title: 'Cards/BonjourCard',
  component: BonjourCard,
  parameters: { layout: 'fullscreen' },
  decorators: [
    (Story) => (
      <ShellFrame>
        <CardGrid>
          <Story />
        </CardGrid>
      </ShellFrame>
    ),
  ],
} satisfies Meta<typeof BonjourCard>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * The browse is deliberately not run on mount (it sends multicast and listens
 * for seconds), so the table only exists after the operator asks for it. The
 * frame must stay inside the card (#2708); see NeighbourCacheCard.
 */
async function expectServicesFitCard(canvasElement: HTMLElement): Promise<void> {
  const canvas = within(canvasElement);
  await userEvent.click(canvas.getByTestId('bonjour-browse'));
  const instance = await canvas.findByText(BONJOUR.services[0]?.instance ?? '');
  const frame = instance.closest('.panel');
  const card = canvas.getByTestId('card');
  if (!frame) {
    throw new Error('the Bonjour service table has no frame around it');
  }
  const cardRight = card.getBoundingClientRect().right;
  expect(frame.scrollWidth - frame.clientWidth, 'the frame scrolls sideways').toBeLessThanOrEqual(
    0,
  );
  expect(
    frame.getBoundingClientRect().right,
    'the frame reaches past its card',
  ).toBeLessThanOrEqual(Math.min(cardRight, window.innerWidth) + 1);
  expect(card.scrollWidth - card.clientWidth, 'the card is wider than its box').toBeLessThanOrEqual(
    0,
  );
}

export const At1280: Story = {
  ...atViewport(1280),
  play: async ({ canvasElement }) => {
    await expectServicesFitCard(canvasElement);
  },
};

export const At1440: Story = {
  ...atViewport(1440),
  play: async ({ canvasElement }) => {
    await expectServicesFitCard(canvasElement);
  },
};
