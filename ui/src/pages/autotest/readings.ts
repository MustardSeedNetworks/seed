import type { TFunction } from 'i18next';
import type { Reading } from '../../types/generated/autotest-response';

/** Reading labels the page words; any other but a cable pair (a ping target) is shown as sent. */
const KNOWN_READINGS = [
  'speed',
  'duplex',
  'autoNegotiation',
  'server',
  'address',
  'subnetMask',
  'gateway',
  'dnsServers',
  'hostname',
  'resolved',
  'timeMs',
  'source',
  'lossPercent',
  'avgMs',
  'nativeVlan',
  'voiceVlan',
  'expectedVlan',
  'ssid',
  'bssid',
  'signal',
  'snr',
  'band',
  'channel',
  'txRate',
] as const;
type KnownReading = (typeof KNOWN_READINGS)[number];

function isKnownReading(label: string): label is KnownReading {
  return KNOWN_READINGS.some((known) => known === label);
}

/** Values the daemon sends as a code; any other is a figure or a unit. */
const KNOWN_VALUES = [
  'crosstalk',
  'false',
  'full',
  'half',
  'impedance_mismatch',
  'lease',
  'ok',
  'open',
  'route',
  'short',
  'split_pair',
  'true',
  'unknown',
  'unreachable',
] as const;
type KnownValue = (typeof KNOWN_VALUES)[number];

function isKnownValue(value: string): value is KnownValue {
  return (KNOWN_VALUES as readonly string[]).includes(value);
}

/** Readings that hold a name or an address, which may read like a code. */
const NAMES: readonly string[] = [
  'ssid',
  'bssid',
  'server',
  'address',
  'subnetMask',
  'gateway',
  'dnsServers',
  'hostname',
  'resolved',
];

const PAIR = 'pair ';
const DECIMAL = /^-?\d+\.(\d+)$/;

type PagesT = TFunction<'pages'>;

export function readingLabel(t: PagesT, { label }: Reading): string {
  if (label.startsWith(PAIR)) {
    return t('autotest.pair', { pair: label.slice(PAIR.length) });
  }
  return isKnownReading(label) ? t(`autotest.reading.${label}`) : label;
}

/** A reading in the user's language, worded as the result sheet words it. */
export function readingValue(t: PagesT, locale: string, { label, value }: Reading): string {
  if (NAMES.includes(label)) {
    return value;
  }
  return value
    .replace('GHz', ' GHz')
    .split(' ')
    .map((part) => {
      const decimals = DECIMAL.exec(part)?.[1]?.length;
      if (decimals !== undefined) {
        return new Intl.NumberFormat(locale, {
          minimumFractionDigits: decimals,
          maximumFractionDigits: decimals,
        }).format(Number(part));
      }
      return isKnownValue(part) ? t(`autotest.value.${part}`) : part;
    })
    .join(' ');
}
