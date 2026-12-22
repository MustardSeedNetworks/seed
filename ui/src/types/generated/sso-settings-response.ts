/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface SSOSettingsResponse {
  providers: SSOProviderSettings[];
}
export interface SSOProviderSettings {
  id: string;
  displayName: string;
  enabled: boolean;
  issuer: string;
  clientId: string;
  clientSecret?: string;
  hasClientSecret: boolean;
  clientSecretNeedsReentry: boolean;
  redirectUrl: string;
  scopes: string[];
  groupsClaim: string;
  roleMap: SSORoleMapping[];
}
export interface SSORoleMapping {
  group: string;
  role: 'viewer' | 'operator' | 'admin';
}
