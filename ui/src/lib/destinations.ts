/**
 * A stored secret belongs to the destination it was entered for, and the
 * server refuses to keep it for another one. These mirror its comparison
 * (internal/config/destinations.go), so a page can ask for the secret before
 * the save is refused.
 */

function canonicalHost(host: string): string {
  return host.trim().toLowerCase().replace(/\.$/, '');
}

function canonicalUrl(raw: string): string {
  if (!URL.canParse(raw)) {
    return raw.trim();
  }
  // Parsing lowers the scheme and host and drops the default port.
  const url = new URL(raw);
  const port = url.port === '' ? '' : `:${url.port}`;
  const path = url.pathname.replace(/\/+$/, '');
  return `${url.protocol}//${canonicalHost(url.hostname)}${port}${path}${url.search}${url.hash}`;
}

/** Whether two spellings name one address. */
export function sameUrl(a: string, b: string): boolean {
  return canonicalUrl(a) === canonicalUrl(b);
}

export interface MailRelay {
  host: string;
  /** 0 means the TLS mode's submission port. */
  port: number;
  tls: 'starttls' | 'tls';
}

/** Whether both are one mail relay, reached the same way. */
export function sameRelay(a: MailRelay, b: MailRelay): boolean {
  const port = (relay: MailRelay): number => relay.port || (relay.tls === 'tls' ? 465 : 587);
  return a.tls === b.tls && port(a) === port(b) && canonicalHost(a.host) === canonicalHost(b.host);
}
