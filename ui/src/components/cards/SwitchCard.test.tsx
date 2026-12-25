import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { SwitchCard, type VlanData } from './SwitchCard';

const none: VlanData = {
  nativeVlan: null,
  taggedVlans: [],
  voiceVlan: null,
  configured: { enabled: false, id: 0 },
};

describe('SwitchCard tagged VLANs', () => {
  it('tells no VLAN from one that the system does not report', () => {
    const { rerender } = render(<SwitchCard data={null} vlanData={none} />);
    expect(screen.queryByText('Tagged VLANs')).toBeNull();

    rerender(<SwitchCard data={null} vlanData={{ ...none, taggedVlansUnknown: true }} />);
    expect(screen.getByText('Not reported by the driver')).toBeInTheDocument();

    rerender(<SwitchCard data={null} vlanData={{ ...none, taggedVlans: [30] }} />);
    expect(screen.getByText('30')).toBeInTheDocument();
    expect(screen.queryByText('Not reported by the driver')).toBeNull();
  });
});
