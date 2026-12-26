/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface WiFiResponse {
  interface: string;
  wireless: boolean;
  status: 'associated' | 'detailsWithheld' | 'notAssociated' | 'unknown';
  connected?: boolean;
  ssid?: string;
  bssid?: string;
  signal?: number;
  channel?: number;
  frequency?: number;
  security?: string;
  band?: '2.4GHz' | '5GHz' | '6GHz';
  noiseDbm?: number;
  snrDb?: number;
  channelWidthMhz?: number;
  txRateMbps?: number;
  rxRateMbps?: number;
  reason?: string;
  remediation?: string;
  withheldBy?: 'macos' | 'windows';
  cause?: 'serviceOff' | 'noAdapter' | 'failed';
}
