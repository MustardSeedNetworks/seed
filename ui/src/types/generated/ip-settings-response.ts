/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface IPSettingsResponse {
  interface: string;
  mode: string;
  address?: string;
  netmask?: string;
  gateway?: string;
  dns?: string[];
  staticIsTemporary: boolean;
  noDhcp?: IPSettingsRefusal;
  noStatic?: IPSettingsRefusal;
}
export interface IPSettingsRefusal {
  message: string;
  hint?: string;
}
