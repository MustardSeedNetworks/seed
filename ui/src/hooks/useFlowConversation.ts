/**
 * Data hook for the flow explorer's drilldown (UI-SEED-23): one
 * conversation's traffic each way and its newest flows. The server keeps
 * individual flows only for the raw horizon, so the response's window can be
 * shorter than the range asked for.
 */

import { useEffect, useState } from 'react';
import { api } from '../api/client';
import type { FlowConversationResponse } from '../types/generated/flow-conversation-response';
import type { FlowRange } from './useFlowTops';

/** A conversation: two hosts and an IP protocol, either direction. */
export interface FlowConversationKey {
  addrA: string;
  addrB: string;
  protocol: number;
}

export interface UseFlowConversationResult {
  /** Null while the read for the current key and range is in flight. */
  detail: FlowConversationResponse | null;
  error: string | null;
}

export function useFlowConversation(
  key: FlowConversationKey,
  range: FlowRange,
): UseFlowConversationResult {
  const [detail, setDetail] = useState<FlowConversationResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { addrA, addrB, protocol } = key;

  useEffect(() => {
    let cancelled = false;
    const query = new URLSearchParams({
      a: addrA,
      b: addrB,
      protocol: String(protocol),
      range,
    }).toString();
    setDetail(null);
    setError(null);
    api
      .get<FlowConversationResponse>(`/api/v1/flows/conversation?${query}`)
      .then((body) => {
        if (!cancelled) {
          setDetail(body);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(err instanceof Error ? err.message : String(err));
        }
      });
    return (): void => {
      cancelled = true;
    };
  }, [addrA, addrB, protocol, range]);

  return { detail, error };
}
