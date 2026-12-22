/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface LTIEndpointResponse {
  authType: 'none' | 'basic' | 'bearer';
  credentials?: CheckCredentials;
  clearCredentials?: boolean;
  credentialsSet?: boolean;
  name: string;
  launchUrl: string;
  enabled: boolean;
}
export interface CheckCredentials {
  username?: string;
  password?: string;
  bearerToken?: string;
}
