/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface TelemetryHistoryResponse {
  interface: string;
  from: string;
  to: string;
  points: TelemetryHourPoint[];
}
export interface TelemetryHourPoint {
  bucket: string;
  gatewayLatencyMs?: number;
  gatewayLossPct?: number;
  dnsQueryMs?: number;
  linkSamples: number;
  linkDownSamples: number;
}
