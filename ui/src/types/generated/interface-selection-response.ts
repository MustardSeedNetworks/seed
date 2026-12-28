/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface InterfaceSelectionResponse {
  interface: string;
  isWireless: boolean;
  available: boolean;
  type?: string;
  up: boolean;
  friendlyName?: string;
  warning?: string;
  warningHint?: string;
  activeInterfaces?: string[];
  automatic: boolean;
  awaited?: string;
  awaitedMessage?: string;
  notApproved?: string;
  notApprovedHint?: string;
}
