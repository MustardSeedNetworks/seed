/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface RogueDHCPConfigResponse {
  enabled: boolean;
  knownServers: KnownDHCPServer[];
  alertOnDetection: boolean;
  interface: string;
}
export interface KnownDHCPServer {
  address: string;
  hardwareAddresses: string[];
}
