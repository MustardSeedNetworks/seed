import { act, renderHook } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { useCardState } from './useCardState';

const up = { linkUp: true, carrier: true, hasIP: true };
const gone = { linkUp: false, carrier: false, hasIP: false, missing: true };
const measured = ['cable', 'vlan', 'switch', 'wifi', 'dhcp', 'dns', 'gateway'];

describe('useCardState without the interface', () => {
  it('shows nothing measured on it, also what arrives later, until it is back', () => {
    const { result } = renderHook(() => useCardState());
    const send = (cardId: string, data: unknown): void =>
      act(() => result.current.handleCardUpdate({ cardId, data }));

    send('link', up);
    send('publicip', { ipv4: '203.0.113.7' });
    for (const cardId of measured) {
      send(cardId, { from: cardId });
    }
    expect(result.current.cards.gateway).not.toBeNull();

    send('link', gone);
    send('gateway', { from: 'a late answer' });
    expect(result.current.cards).toMatchObject({
      link: gone,
      publicip: { ipv4: '203.0.113.7' },
      ...Object.fromEntries(measured.map((cardId) => [cardId, null])),
    });

    send('link', up);
    expect(result.current.cards.gateway).not.toBeNull();
  });
});
