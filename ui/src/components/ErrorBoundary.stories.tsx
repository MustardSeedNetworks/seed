import type { Meta, StoryObj } from '@storybook/react-vite';
import { ErrorBoundary } from './ErrorBoundary';

const meta = {
  title: 'App/ErrorBoundary',
  component: ErrorBoundary,
  parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof ErrorBoundary>;

export default meta;

type Story = StoryObj<typeof meta>;

function Crash(): React.JSX.Element {
  throw new Error('Storybook induced crash');
}

export const Default: Story = {
  args: { children: null },
  render: () => (
    <ErrorBoundary>
      <div className="p-6 text-text-base">Child content renders normally.</div>
    </ErrorBoundary>
  ),
};

export const WithError: Story = {
  args: { children: null },
  render: () => (
    <ErrorBoundary>
      <Crash />
    </ErrorBoundary>
  ),
};
