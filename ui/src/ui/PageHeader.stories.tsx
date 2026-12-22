import { Button } from '@mustardseednetworks/ui-shared/Button';
import { PageHeader } from '@mustardseednetworks/ui-shared/PageHeader';
import type { Meta, StoryObj } from '@storybook/react-vite';
import { expect, fn, within } from 'storybook/test';

/** Seed's Security page header in Spanish, the longest title and button pair. */
const meta = {
  title: 'UI/PageHeader',
  component: PageHeader,
  args: {
    kicker: 'Pruebas',
    title: 'Seguridad',
    subtitle: 'Auditoría de aislamiento de la red de invitados y comprobaciones de seguridad.',
    breadcrumbs: [{ label: 'Inicio', href: '/' }, { label: 'Seguridad' }],
    breadcrumbsLabel: 'Ruta de navegación',
    help: { label: 'Abrir ayuda de Seguridad', onClick: fn() },
    actions: <Button variant="primary">Ejecutar todas las pruebas</Button>,
  },
} satisfies Meta<typeof PageHeader>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Desktop: Story = {};

/** Below 640px the action stacks under the title and description. */
export const Phone: Story = {
  globals: { viewport: { value: 'mobile1' } },
  play: async ({ canvasElement }) => {
    const canvas = within(canvasElement);
    const text = canvas.getByTestId('page-header-description').getBoundingClientRect();
    const action = canvas.getByRole('button', { name: 'Ejecutar todas las pruebas' });
    await expect(action.getBoundingClientRect().top).toBeGreaterThanOrEqual(text.bottom);
  },
};
