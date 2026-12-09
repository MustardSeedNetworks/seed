/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface FlowConversationResponse {
  window: HistoryWindowResponse;
  addrA: string;
  addrB: string;
  protocol: number;
  aToB: Direction;
  bToA: Direction;
  flows: Flow[];
}
export interface HistoryWindowResponse {
  from: string;
  to: string;
  days: number;
  resolution: string;
  source: string;
  clamped: boolean;
  requestedDays: number;
}
export interface Direction {
  flows: number;
  bytes: number;
  packets: number;
}
export interface Flow {
  id: number;
  start: string;
  end: string;
  srcAddr: string;
  srcPort: number;
  dstAddr: string;
  dstPort: number;
  tcpFlags: number;
  bytes: number;
  packets: number;
  application: string;
  exporter: string;
}
