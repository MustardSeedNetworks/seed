import { describe, expect, it } from 'vitest';
import { formatRoom } from './formatRoom';

describe('formatRoom', () => {
  it.each([
    [300 * 2 ** 20 + 1, 'en-US', '301 MB'],
    [1.41 * 2 ** 30, 'en-US', '1.5 GB'],
    [1.41 * 2 ** 30, 'es-ES', '1,5 GB'],
  ])('rounds %d bytes up', (bytes, locale, text) => {
    expect(formatRoom(bytes, locale)).toBe(text);
  });
});
