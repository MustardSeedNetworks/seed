import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, within } from 'storybook/test';
import { WIDE_IPV6 } from '../../test/cardTableFixtures';
import { atViewport, onSameLine, ShellFrame } from '../../test/storybook/layout';
import { CardGrid } from '../../ui/CardGrid';
import { NeighbourCacheCard } from './NeighbourCacheCard';

const meta = {
  title: 'Cards/NeighbourCacheCard',
  component: NeighbourCacheCard,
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
} satisfies Meta<typeof NeighbourCacheCard>;

export default meta;
type Story = StoryObj<typeof meta>;

/**
 * The shared DataTable scrolls sideways inside its own frame by design, so the
 * frame is what must stay inside the card: the card clips its own content, and
 * the page never overflows, so a page-level width check cannot see a frame
 * that pushes past it (#2708). The table is found by tag, not by the
 * `overflow-x-auto` class the fix removed, so the check cannot pass vacuously
 * on the change it verifies.
 */
async function expectTableFitsCard(canvasElement: HTMLElement): Promise<void> {
  const canvas = within(canvasElement);
  const address = await canvas.findByText(WIDE_IPV6);
  const frame = address.closest('.panel');
  const card = canvas.getByTestId('card');
  if (!(frame && card)) {
    throw new Error('the neighbour table has no frame or card around it');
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

/**
 * Fitting must not be bought with height. The address and its IPv4/IPv6 tag are
 * one line, and truncating the address needs a block or flex child, which is
 * the edit that silently wraps the tag onto a second line and doubles every
 * row. Overlapping boxes rather than a tolerance on their tops: the two spans
 * are baseline-aligned at different type sizes, so their tops differ by a font
 * metric that varies by engine.
 */
async function expectFamilyTagOnTheAddressLine(canvasElement: HTMLElement): Promise<void> {
  const canvas = within(canvasElement);
  const cell = (await canvas.findByText(WIDE_IPV6)).closest('td');
  const tag = cell ? within(cell).getByText('IPv6') : null;
  const address = cell?.querySelector('span');
  if (!(tag && address)) {
    throw new Error('the neighbour address or its family tag was not found');
  }
  expect(
    onSameLine(address.getBoundingClientRect(), tag.getBoundingClientRect()),
    'the address family tag wrapped onto its own line',
  ).toBe(true);
}

export const At1280: Story = {
  ...atViewport(1280),
  play: async ({ canvasElement }) => {
    await expectTableFitsCard(canvasElement);
    await expectFamilyTagOnTheAddressLine(canvasElement);
  },
};

export const At1440: Story = {
  ...atViewport(1440),
  play: async ({ canvasElement }) => {
    await expectTableFitsCard(canvasElement);
    await expectFamilyTagOnTheAddressLine(canvasElement);
  },
};
