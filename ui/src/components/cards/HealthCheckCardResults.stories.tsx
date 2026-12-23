import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import { HEALTH_CHECK_SECTIONS } from '../../test/healthCheckResults';
import { atViewport, documentOverflow, reachesPast, ShellFrame } from '../../test/storybook/layout';
import { CardGrid } from '../../ui/CardGrid';
import { HealthCheckCard } from './HealthCheckCard';

/**
 * The widest realistic results from every probe family, run through the card
 * at each published width (#461). The failing row is last in every section, so
 * the same fixture backs the ordering test in HealthCheckCard.test.tsx.
 */
const meta = {
  title: 'Cards/HealthCheckCard results',
  component: HealthCheckCard,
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
} satisfies Meta<typeof HealthCheckCard>;

export default meta;
type Story = StoryObj<typeof meta>;

async function runAndExpectFit(canvasElement: HTMLElement): Promise<void> {
  const canvas = within(canvasElement);
  await userEvent.click(canvas.getByTestId('health-check-run'));
  // Every section must be rendered before anything is measured, or the
  // assertions pass against a card that is still loading.
  const lastFailing = HEALTH_CHECK_SECTIONS.at(-1)?.failing ?? '';
  await canvas.findByText(lastFailing, { exact: true });

  const card = canvas.getByTestId('card');
  expect(reachesPast(card), 'health check content reaches past the card').toEqual([]);
  expect(documentOverflow(), 'the page scrolls sideways').toBeLessThanOrEqual(0);

  // Fitting must not be bought by breaking short values: a long certificate
  // issuer squeezed "TLS 1.3" onto two lines. One line is shorter than twice
  // its own line height.
  const tls = canvas.getByText('TLS 1.3', { exact: true });
  const lineHeight = Number.parseFloat(getComputedStyle(tls).lineHeight);
  expect(tls.getBoundingClientRect().height, 'the TLS version wrapped').toBeLessThan(
    lineHeight * 2,
  );
}

export const At390: Story = {
  ...atViewport(390, 844),
  play: ({ canvasElement }) => runAndExpectFit(canvasElement),
};

export const At768: Story = {
  ...atViewport(768, 1024),
  play: ({ canvasElement }) => runAndExpectFit(canvasElement),
};

export const At1280: Story = {
  ...atViewport(1280),
  play: ({ canvasElement }) => runAndExpectFit(canvasElement),
};

export const At1440: Story = {
  ...atViewport(1440),
  play: ({ canvasElement }) => runAndExpectFit(canvasElement),
};
