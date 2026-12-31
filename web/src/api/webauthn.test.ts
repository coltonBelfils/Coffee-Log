import { afterEach, describe, expect, it, vi } from "vitest";
import {
  base64UrlToBuffer,
  bufferToBase64Url,
  createPasskey,
  getPasskey,
  isWebAuthnSupported,
  WebAuthnError,
} from "./webauthn";

const originalPublicKeyCredential = window.PublicKeyCredential;
const originalCredentials = navigator.credentials;

function setWebAuthnMock(mock: {
  create?: (options?: CredentialCreationOptions) => Promise<Credential | null>;
  get?: (options?: CredentialRequestOptions) => Promise<Credential | null>;
}) {
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: function PublicKeyCredential() {},
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: mock,
  });
}

afterEach(() => {
  Object.defineProperty(window, "PublicKeyCredential", {
    configurable: true,
    value: originalPublicKeyCredential,
  });
  Object.defineProperty(navigator, "credentials", {
    configurable: true,
    value: originalCredentials,
  });
  vi.restoreAllMocks();
});

describe("webauthn helper", () => {
  it("round-trips base64url buffers without padding", () => {
    const bytes = new Uint8Array([0, 251, 252, 253, 254, 255, 62, 63]);
    const encoded = bufferToBase64Url(bytes);
    expect(encoded).not.toMatch(/[+/=]/);
    const decoded = new Uint8Array(base64UrlToBuffer(encoded));
    expect(Array.from(decoded)).toEqual(Array.from(bytes));
  });

  it("reports WebAuthn support accurately", () => {
    Object.defineProperty(window, "PublicKeyCredential", { configurable: true, value: undefined });
    expect(isWebAuthnSupported()).toBe(false);

    setWebAuthnMock({ create: vi.fn(), get: vi.fn() });
    expect(isWebAuthnSupported()).toBe(true);
  });

  it("serializes registration options and credential payloads", async () => {
    const challenge = bufferToBase64Url(new Uint8Array([1, 2, 3, 4]));
    const userId = bufferToBase64Url(new Uint8Array([5, 6, 7, 8]));
    const excludedId = bufferToBase64Url(new Uint8Array([9, 10]));

    const createSpy = vi.fn(async (opts?: CredentialCreationOptions) => {
      const pk = opts?.publicKey;
      expect(pk?.challenge).toBeInstanceOf(ArrayBuffer);
      expect(Array.from(new Uint8Array(pk!.challenge as ArrayBuffer))).toEqual([1, 2, 3, 4]);
      expect(Array.from(new Uint8Array(pk!.user.id as ArrayBuffer))).toEqual([5, 6, 7, 8]);
      expect(Array.from(new Uint8Array(pk!.excludeCredentials![0]!.id as ArrayBuffer))).toEqual([9, 10]);

      return {
        id: "cred-1",
        rawId: new Uint8Array([11, 12]).buffer,
        type: "public-key",
        authenticatorAttachment: "platform",
        getClientExtensionResults: () => ({}),
        response: {
          clientDataJSON: new Uint8Array([13, 14]).buffer,
          attestationObject: new Uint8Array([15, 16]).buffer,
          getTransports: () => ["internal"],
        },
      } as unknown as Credential;
    });

    setWebAuthnMock({ create: createSpy, get: vi.fn() });

    const result = await createPasskey({
      publicKey: {
        rp: { name: "Coffee Log", id: "localhost" },
        user: { id: userId, name: "a@example.com", displayName: "A" },
        challenge,
        pubKeyCredParams: [{ type: "public-key", alg: -7 }],
        excludeCredentials: [{ type: "public-key", id: excludedId }],
      },
    });

    expect(result).toEqual({
      id: "cred-1",
      rawId: bufferToBase64Url(new Uint8Array([11, 12])),
      type: "public-key",
      authenticatorAttachment: "platform",
      clientExtensionResults: {},
      response: {
        clientDataJSON: bufferToBase64Url(new Uint8Array([13, 14])),
        attestationObject: bufferToBase64Url(new Uint8Array([15, 16])),
        transports: ["internal"],
      },
    });
  });

  it("serializes assertion payloads and omits empty userHandle", async () => {
    const challenge = bufferToBase64Url(new Uint8Array([21, 22]));
    const getSpy = vi.fn(async (opts?: CredentialRequestOptions) => {
      expect(Array.from(new Uint8Array(opts!.publicKey!.challenge as ArrayBuffer))).toEqual([21, 22]);
      return {
        id: "cred-2",
        rawId: new Uint8Array([31, 32]).buffer,
        type: "public-key",
        getClientExtensionResults: () => ({}),
        response: {
          clientDataJSON: new Uint8Array([33]).buffer,
          authenticatorData: new Uint8Array([34]).buffer,
          signature: new Uint8Array([35]).buffer,
          userHandle: new ArrayBuffer(0),
        },
      } as unknown as Credential;
    });

    setWebAuthnMock({ create: vi.fn(), get: getSpy });

    const result = await getPasskey({
      publicKey: {
        challenge,
        rpId: "localhost",
      },
    });

    expect(result).toEqual({
      id: "cred-2",
      rawId: bufferToBase64Url(new Uint8Array([31, 32])),
      type: "public-key",
      clientExtensionResults: {},
      response: {
        clientDataJSON: bufferToBase64Url(new Uint8Array([33])),
        authenticatorData: bufferToBase64Url(new Uint8Array([34])),
        signature: bufferToBase64Url(new Uint8Array([35])),
      },
    });
  });

  it("normalizes NotAllowedError into a user-friendly message", async () => {
    const canceled = new DOMException("The operation was aborted", "NotAllowedError");
    setWebAuthnMock({
      create: vi.fn().mockRejectedValue(canceled),
      get: vi.fn().mockRejectedValue(canceled),
    });

    await expect(
      createPasskey({ publicKey: { challenge: "AQID", user: { id: "BAUG" } } }),
    ).rejects.toMatchObject({
      name: "WebAuthnError",
      message: "Passkey request was canceled or timed out.",
    });

    await expect(getPasskey({ publicKey: { challenge: "AQID" } })).rejects.toMatchObject({
      name: "WebAuthnError",
      message: "Passkey request was canceled or timed out.",
    });
    expect(WebAuthnError).toBeDefined();
  });
});
