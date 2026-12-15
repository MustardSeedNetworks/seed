/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface SetupStatusResponse {
  needsSetup: boolean;
  suggestedPassword?: string;
  username: string;
  setupCodeStep?: HostStep;
}
export interface HostStep {
  file: string;
  command: string;
  shell: string;
}
