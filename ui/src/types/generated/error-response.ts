/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface Body {
  code: string;
  message: string;
  hint?: string;
  field?: string;
  requestId: string;
  retryAfter?: number;
  details?: Detail[];
}
export interface Detail {
  field?: string;
  reason: string;
}
