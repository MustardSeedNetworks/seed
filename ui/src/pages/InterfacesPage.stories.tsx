import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, userEvent, within } from 'storybook/test';
import { INTERFACES } from '../test/interfaceFixtures';
import { must } from '../test/must';
import { atViewport, documentOverflow } from '../test/storybook/layout';
import { InterfacesPage } from './InterfacesPage';

const meta = {
  title: 'Pages/InterfacesPage',
  component: InterfacesPage,
} satisfies Meta<typeof InterfacesPage>;

export default meta;
type Story = StoryObj<typeof meta>;

const [busiest] = INTERFACES;

export const TableFitsAPhone: Story = {
  ...atViewport(390, 844),
  play: async ({ canvasElement }) => {
    const table = await within(canvasElement).findByTestId('interfaces-table');
    const box = must(table.parentElement, 'the table scroll box');
    expect(table.scrollWidth - box.clientWidth, 'the table scrolls sideways').toBeLessThanOrEqual(
      0,
    );
    expect(documentOverflow(), 'the page scrolls sideways').toBeLessThanOrEqual(0);
  },
};

export const HistoryFitsAPhone: Story = {
  ...atViewport(390, 844),
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    await userEvent.click(await canvas.findByRole('button', { name: must(busiest).name }));
    await canvas.findByTestId('interface-history-traffic');
    expect(documentOverflow(), 'the page scrolls sideways').toBeLessThanOrEqual(0);
  },
};
