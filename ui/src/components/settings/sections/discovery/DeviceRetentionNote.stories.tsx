import type { Meta, StoryObj } from '@storybook/react-vite';
import { HttpResponse, http } from 'msw';
import type { DeviceRetentionResponse } from '../../../../types/generated/device-retention-response';
import { DeviceRetentionNote } from './DeviceRetentionNote';

const meta = {
  title: 'Settings/DeviceRetentionNote',
  component: DeviceRetentionNote,
} satisfies Meta<typeof DeviceRetentionNote>;

export default meta;

type Story = StoryObj<typeof meta>;

function answers(body: DeviceRetentionResponse) {
  return [http.get('*/api/v1/security/devices/retention', () => HttpResponse.json(body))];
}

export const WithDevicesNobodyChecks: Story = {
  parameters: {
    msw: answers({
      scanDays: 450,
      networkNotKnown: 12,
      networkNotScanned: 1,
      linkLocalNotKnown: 1,
      notAsked: 3,
    }),
  },
};

export const KeepsEverything: Story = {
  parameters: {
    msw: answers({
      scanDays: 0,
      networkNotKnown: 0,
      networkNotScanned: 0,
      linkLocalNotKnown: 0,
      notAsked: 0,
    }),
  },
};
