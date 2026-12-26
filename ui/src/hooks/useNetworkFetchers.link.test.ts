import { act, renderHook } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { useCardState } from './useCardState';
import { useNetworkFetchers } from './useNetworkFetchers';

afterEach(() => {
  vi.unstubAllGlobals();
});

it('stops showing the link when the daemon does not know the interface any more', async () => {
  const { result } = renderHook(() => {
    const state = useCardState();
    const { fetchLinkData } = useNetworkFetchers({
      currentInterfaceRef: { current: 'eth0' },
      setCards: state.setCards,
      setInterfaces: vi.fn(),
      setNetworkDiscovery: vi.fn(),
      networkDiscoveryAbortRef: { current: null },
      prevLinkUpRef: state.prevLinkUpRef,
      cableSupported: false,
    });
    return { fetchLinkData, link: state.cards.link };
  });

  const up = { linkUp: true, carrier: true, hasIP: true };
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json(up)));
  await act(() => result.current.fetchLinkData());
  expect(result.current.link).toMatchObject({ linkUp: true });

  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, { status: 404 })));
  await act(() => result.current.fetchLinkData());
  expect(result.current.link).toMatchObject({ linkUp: false, missing: true });
});
