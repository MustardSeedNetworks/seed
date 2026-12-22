import { describe, expect, it } from 'vitest';
import { type MailRelay, sameRelay, sameUrl } from './destinations';

describe('sameUrl', () => {
  it.each([
    ['HTTPS://API.example.:443/v1/', true],
    [' https://api.example/v1 ', true],
    ['http://api.example/v1', false],
    ['https://api.example:8443/v1', false],
    ['https://api.example/V1', false],
    ['https://api.example/v1?a=1', false],
    ['https://other.example/v1', false],
    ['', false],
  ])('compares %j with the stored address: %s', (other, same) => {
    expect(sameUrl('https://api.example/v1', other)).toBe(same);
  });
});

describe('sameRelay', () => {
  const stored: MailRelay = { host: 'mail.example', port: 0, tls: 'starttls' };
  it.each<[Partial<MailRelay>, boolean]>([
    [{ host: ' Mail.Example. ', port: 587 }, true],
    [{ host: 'other.example' }, false],
    [{ port: 2525 }, false],
    [{ tls: 'tls' }, false],
    [{ tls: 'tls', port: 587 }, false],
  ])('compares %j with the stored relay: %s', (edit, same) => {
    expect(sameRelay(stored, { ...stored, ...edit })).toBe(same);
  });
});
