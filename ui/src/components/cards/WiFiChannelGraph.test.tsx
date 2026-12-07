import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { WifiChannelGraph } from './WiFiChannelGraph';

describe('WifiChannelGraph failure', () => {
  it('shows the scan error with its remediation', () => {
    render(
      <WifiChannelGraph
        data={{
          interface: 'wlan0',
          available: false,
          error: 'The scan needs the Location permission.',
          remediation: 'Grant it in System Settings.',
        }}
      />,
    );

    const error = screen.getByTestId('wifi-scan-error');
    expect(error).toHaveTextContent('The scan needs the Location permission.');
    expect(error).toHaveTextContent('Grant it in System Settings.');
  });
});
