import { vi } from 'vitest';

/**
 * A browser that can use passkeys, which jsdom cannot: `create` and `get`
 * stand in for navigator.credentials and resolve with a credential built by
 * `credential`. vi.unstubAllGlobals() makes the browser one without passkeys again.
 */
export function stubPasskeyBrowser() {
  class BrowserCredential {
    static parseCreationOptionsFromJSON = (options: unknown): unknown => options;
    static parseRequestOptionsFromJSON = (options: unknown): unknown => options;
    readonly #json: unknown;
    constructor(json: unknown) {
      this.#json = json;
    }
    toJSON(): unknown {
      return this.#json;
    }
  }
  const create = vi.fn<() => Promise<unknown>>();
  const get = vi.fn<() => Promise<unknown>>();
  vi.stubGlobal('isSecureContext', true);
  vi.stubGlobal('PublicKeyCredential', BrowserCredential);
  Object.defineProperty(navigator, 'credentials', { configurable: true, value: { create, get } });
  return { create, get, credential: (json: unknown) => new BrowserCredential(json) };
}
