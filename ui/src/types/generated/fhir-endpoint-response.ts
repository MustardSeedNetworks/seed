/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface FHIREndpointResponse {
  name: string;
  baseUrl: string;
  authType: 'none' | 'basic' | 'bearer';
  enabled: boolean;
  credentials?: FHIRCredentials;
  clearCredentials?: boolean;
  credentialsSet?: boolean;
}
export interface FHIRCredentials {
  username?: string;
  password?: string;
  bearerToken?: string;
}
