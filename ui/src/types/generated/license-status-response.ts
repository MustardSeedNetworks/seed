/**
 * AUTO-GENERATED FILE. DO NOT EDIT BY HAND.
 *
 * Regenerate with: `npm run gen-types` (or `make schema && npm run gen-types`
 * after Go DTO changes). The schema source of truth lives at
 * docs/schemas/api/; the Go DTO source lives at internal/api/.
 */
export interface LicenseStatusResponse {
  tier: string;
  tierValue: number;
  isTrialMode: boolean;
  trialDaysLeft?: number;
  canMintTokens: boolean;
  activated: boolean;
  expiresAt?: string;
  expiredTier?: string;
  daysLeft?: number;
  trialAvailable?: boolean;
  features: string[];
  reason?:
    | 'unreadable'
    | 'malformed'
    | 'unverified'
    | 'withdrawn'
    | 'newerVersion'
    | 'expired'
    | 'trialExpired'
    | 'trialStart'
    | 'otherDevice'
    | 'misplaced'
    | 'missing'
    | 'unavailable';
  fix?: HostStep;
  previousTier?: string;
  historyTier?: string;
  historyUntil?: string;
  restartFor?: string;
}
export interface HostStep {
  file: string;
  command: string;
  shell: string;
}
