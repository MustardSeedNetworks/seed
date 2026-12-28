/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface MonitoredInterfacesResponse {
  interfaces: MonitoredInterface[];
}
export interface MonitoredInterface {
  name: string;
  wireless: boolean;
  present: boolean;
  inUse: boolean;
  needsLicense: boolean;
  state?: 'up' | 'down' | 'unknown';
  since?: string;
  changes?: number;
  countedSince?: string;
}
