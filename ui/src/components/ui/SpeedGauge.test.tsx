import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { SpeedGauge } from './SpeedGauge';

describe('SpeedGauge', () => {
  it('names the dial with the caption and the reading it shows', () => {
    render(<SpeedGauge value={1250} label="Descarga" />);

    expect(screen.getByRole('img', { name: 'Descarga: 1.25 Gbps' })).toBeTruthy();
    expect(screen.getByText('1.25')).toBeTruthy();
  });
});
