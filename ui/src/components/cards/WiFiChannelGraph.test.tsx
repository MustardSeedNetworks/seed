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

describe('WifiChannelGraph without a new scan', () => {
  const empty = { networks24Ghz: [], networks5Ghz: [], networks6Ghz: [], scanTime: '' };

  it('does not claim that there are no networks', () => {
    render(
      <WifiChannelGraph data={{ interface: 'wlan0', available: true, old: true, data: empty }} />,
    );
    expect(screen.getByTestId('wifi-graph-old')).toHaveTextContent(/No new scan could be made/);
    expect(screen.queryByText(/No networks detected/)).not.toBeInTheDocument();
  });

  it('says so after a scan that heard none', () => {
    render(<WifiChannelGraph data={{ interface: 'wlan0', available: true, data: empty }} />);
    expect(screen.getByText(/No networks detected/)).toBeInTheDocument();
    expect(screen.queryByTestId('wifi-graph-old')).not.toBeInTheDocument();
  });
});
