/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface WiFiCaptureResponse {
  supported: boolean;
  state: 'off' | 'waiting' | 'on';
  card?: string;
  problem?:
    | 'uplink'
    | 'no_route'
    | 'not_approved'
    | 'unlicensed'
    | 'gave_up'
    | 'switched_on'
    | 'radio_busy'
    | 'connected'
    | 'removed'
    | 'not_given_back';
  restoreCommand: string;
  cards: WiFiCaptureCard[];
}
export interface WiFiCaptureCard {
  name: string;
  network?: string;
  refusal?: 'not_approved' | 'own_connection' | 'unknown_connection' | 'connected';
}
