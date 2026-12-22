/**
 * webauthn transport tests.
 *
 * auth-ui owns the browser ceremony; these cover Seed's half: the endpoints
 * called, that the options reach the ceremony unchanged, that its credential
 * JSON is what finish receives, and that a dismissed prompt reads as a cancel.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import type { WebAuthnCreationOptionsResponse } from '../types/generated/webauthn-creation-options-response';
import type { WebAuthnRequestOptionsResponse } from '../types/generated/webauthn-request-options-response';
import { loginWithPasskey, registerPasskey } from './webauthn';

const authUI = vi.hoisted(() => ({
  supportsPasskeys: vi.fn(() => true),
  createPasskeyCredential: vi.fn(),
  getPasskeyCredential: vi.fn(),
}));
vi.mock('@mustardseednetworks/auth-ui/webauthn', () => authUI);

const mockPost = vi.fn<(path: string, body?: unknown) => Promise<unknown>>();
vi.mock('../api', () => ({
  api: { post: (path: string, body?: unknown): Promise<unknown> => mockPost(path, body) },
}));

// The options as register/begin and login/begin send them.
const CREATION_OPTIONS: WebAuthnCreationOptionsResponse = {
  publicKey: {
    rp: { name: 'Seed', id: 'localhost' },
    user: { id: 'AAAAAAAAAAE', name: 'admin', displayName: 'admin' },
    challenge: 'AAAAAAAAAAE',
    pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
    timeout: 300000,
    authenticatorSelection: {
      requireResidentKey: true,
      residentKey: 'required',
      userVerification: 'required',
    },
    attestation: 'none',
  },
};

const REQUEST_OPTIONS: WebAuthnRequestOptionsResponse = {
  publicKey: {
    challenge: 'AAAAAAAAAAE',
    timeout: 300000,
    rpId: 'localhost',
    userVerification: 'required',
  },
};

const attestation = {
  id: 'cred-1',
  rawId: 'AQID',
  type: 'public-key',
  clientExtensionResults: {},
  response: { clientDataJSON: 'BA', attestationObject: 'Bg', transports: ['internal'] },
};

const assertion = {
  id: 'cred-1',
  rawId: 'CQ',
  type: 'public-key',
  clientExtensionResults: {},
  response: {
    clientDataJSON: 'AQ',
    authenticatorData: 'Ag',
    signature: 'Aw',
    userHandle: 'AAAAAAAAAAE',
  },
};

beforeEach(() => {
  authUI.supportsPasskeys.mockReturnValue(true);
});

afterEach(() => {
  vi.clearAllMocks();
});

describe('registerPasskey', () => {
  it('runs the ceremony on the begin options and posts its credential to finish', async () => {
    mockPost.mockImplementation((endpoint: string) =>
      Promise.resolve(endpoint.endsWith('/register/begin') ? CREATION_OPTIONS : {}),
    );
    authUI.createPasskeyCredential.mockResolvedValue(attestation);

    await registerPasskey('Laptop');

    expect(authUI.createPasskeyCredential).toHaveBeenCalledWith(CREATION_OPTIONS.publicKey);
    expect(mockPost.mock.calls).toEqual([
      ['/api/v1/auth/webauthn/register/begin', {}],
      ['/api/v1/auth/webauthn/register/finish', { name: 'Laptop', credential: attestation }],
    ]);
  });

  it('reports a dismissed prompt as a cancel and never calls finish', async () => {
    mockPost.mockResolvedValue(CREATION_OPTIONS);
    authUI.createPasskeyCredential.mockRejectedValue(new DOMException('no', 'NotAllowedError'));

    await expect(registerPasskey('Laptop')).rejects.toThrow(/cancelled/i);
    expect(mockPost).toHaveBeenCalledTimes(1);
  });

  it('passes other ceremony failures through untouched', async () => {
    mockPost.mockResolvedValue(CREATION_OPTIONS);
    const failure = new DOMException('already enrolled', 'InvalidStateError');
    authUI.createPasskeyCredential.mockRejectedValue(failure);

    await expect(registerPasskey('Laptop')).rejects.toBe(failure);
  });

  it('refuses on a browser with no WebAuthn rather than calling begin', async () => {
    authUI.supportsPasskeys.mockReturnValue(false);

    await expect(registerPasskey('Laptop')).rejects.toThrow(/cannot create a passkey/i);
    expect(mockPost).not.toHaveBeenCalled();
  });
});

describe('loginWithPasskey', () => {
  it('names no account: the passkey the browser offers does', async () => {
    mockPost.mockImplementation((endpoint: string) =>
      Promise.resolve(
        endpoint.endsWith('/login/begin') ? REQUEST_OPTIONS : { token: 'access-token' },
      ),
    );
    authUI.getPasskeyCredential.mockResolvedValue(assertion);

    const result = await loginWithPasskey();

    expect(authUI.getPasskeyCredential).toHaveBeenCalledWith(REQUEST_OPTIONS.publicKey);
    expect(mockPost.mock.calls).toEqual([
      ['/api/v1/auth/webauthn/login/begin', {}],
      ['/api/v1/auth/webauthn/login/finish', assertion],
    ]);
    expect(result.token).toBe('access-token');
  });

  it('reports a dismissed prompt as a cancel', async () => {
    mockPost.mockResolvedValue(REQUEST_OPTIONS);
    authUI.getPasskeyCredential.mockRejectedValue(new DOMException('no', 'NotAllowedError'));

    await expect(loginWithPasskey()).rejects.toThrow(/sign-in was cancelled/i);
  });
});
