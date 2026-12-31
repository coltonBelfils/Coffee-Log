export class WebAuthnError extends Error {
  constructor(message: string, readonly cause?: unknown) {
    super(message);
    this.name = "WebAuthnError";
  }
}

export function isWebAuthnSupported(): boolean {
  return (
    typeof window !== "undefined" &&
    typeof window.PublicKeyCredential !== "undefined" &&
    typeof navigator !== "undefined" &&
    typeof navigator.credentials?.create === "function" &&
    typeof navigator.credentials?.get === "function"
  );
}

export function base64UrlToBuffer(value: string): ArrayBuffer {
  const padded = value.replace(/-/g, "+").replace(/_/g, "/");
  const padLength = (4 - (padded.length % 4)) % 4;
  const binary = atob(padded + "=".repeat(padLength));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes.buffer;
}

export function bufferToBase64Url(value: ArrayBuffer | ArrayBufferView): string {
  const bytes =
    value instanceof ArrayBuffer
      ? new Uint8Array(value)
      : new Uint8Array(value.buffer, value.byteOffset, value.byteLength);
  let binary = "";
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function unwrapPublicKeyOptions(options: Record<string, unknown>): Record<string, unknown> {
  const nested = options.publicKey;
  if (nested && typeof nested === "object" && !Array.isArray(nested)) {
    return nested as Record<string, unknown>;
  }
  return options;
}

function decodeCredentialDescriptors(raw: unknown): PublicKeyCredentialDescriptor[] | undefined {
  if (!Array.isArray(raw)) {
    return undefined;
  }
  return raw.map((item) => {
    const entry = item as Record<string, unknown>;
    const descriptor: PublicKeyCredentialDescriptor = {
      type: (entry.type as PublicKeyCredentialType | undefined) ?? "public-key",
      id: base64UrlToBuffer(String(entry.id ?? "")),
    };
    if (Array.isArray(entry.transports)) {
      descriptor.transports = entry.transports as AuthenticatorTransport[];
    }
    return descriptor;
  });
}

function normalizeWebAuthnError(err: unknown, fallback: string): WebAuthnError {
  if (err instanceof WebAuthnError) {
    return err;
  }
  const name =
    err && typeof err === "object" && "name" in err && typeof err.name === "string"
      ? err.name
      : "";
  switch (name) {
    case "NotAllowedError":
    case "AbortError":
      return new WebAuthnError("Passkey request was canceled or timed out.", err);
    case "InvalidStateError":
      return new WebAuthnError("A passkey for this account is already registered on this device.", err);
    case "SecurityError":
      return new WebAuthnError("Passkeys require a secure HTTPS connection (or localhost).", err);
    case "NotSupportedError":
      return new WebAuthnError("This browser or device does not support passkeys.", err);
    default:
      return new WebAuthnError(err instanceof Error && err.message ? err.message : fallback, err);
  }
}

export async function createPasskey(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  if (!isWebAuthnSupported()) {
    throw new WebAuthnError("This browser does not support passkeys.");
  }
  const raw = unwrapPublicKeyOptions(options);
  const rawUser = raw.user as Record<string, unknown> | undefined;
  if (!raw.challenge || !rawUser?.id) {
    throw new WebAuthnError("Invalid passkey registration options returned by the server.");
  }

  const publicKey: PublicKeyCredentialCreationOptions = {
    ...(raw as unknown as PublicKeyCredentialCreationOptions),
    challenge: base64UrlToBuffer(String(raw.challenge)),
    user: {
      ...(rawUser as unknown as PublicKeyCredentialUserEntity),
      id: base64UrlToBuffer(String(rawUser.id)),
    },
  };
  const excludeCredentials = decodeCredentialDescriptors(raw.excludeCredentials);
  if (excludeCredentials) {
    publicKey.excludeCredentials = excludeCredentials;
  }

  let credential: Credential | null;
  try {
    credential = await navigator.credentials.create({ publicKey });
  } catch (err) {
    throw normalizeWebAuthnError(err, "Unable to create passkey.");
  }

  if (!credential || credential.type !== "public-key") {
    throw new WebAuthnError("No passkey was created.");
  }

  const pk = credential as PublicKeyCredential;
  const response = pk.response as AuthenticatorAttestationResponse;
  const serializedResponse: Record<string, unknown> = {
    clientDataJSON: bufferToBase64Url(response.clientDataJSON),
    attestationObject: bufferToBase64Url(response.attestationObject),
  };
  if (typeof response.getTransports === "function") {
    const transports = response.getTransports();
    if (transports.length > 0) {
      serializedResponse.transports = transports;
    }
  }

  const out: Record<string, unknown> = {
    id: pk.id,
    rawId: bufferToBase64Url(pk.rawId),
    type: pk.type,
    clientExtensionResults:
      typeof pk.getClientExtensionResults === "function" ? pk.getClientExtensionResults() : {},
    response: serializedResponse,
  };
  if (pk.authenticatorAttachment) {
    out.authenticatorAttachment = pk.authenticatorAttachment;
  }
  return out;
}

export async function getPasskey(options: Record<string, unknown>): Promise<Record<string, unknown>> {
  if (!isWebAuthnSupported()) {
    throw new WebAuthnError("This browser does not support passkeys.");
  }
  const raw = unwrapPublicKeyOptions(options);
  if (!raw.challenge) {
    throw new WebAuthnError("Invalid passkey sign-in options returned by the server.");
  }

  const publicKey: PublicKeyCredentialRequestOptions = {
    ...(raw as unknown as PublicKeyCredentialRequestOptions),
    challenge: base64UrlToBuffer(String(raw.challenge)),
  };
  const allowCredentials = decodeCredentialDescriptors(raw.allowCredentials);
  if (allowCredentials) {
    publicKey.allowCredentials = allowCredentials;
  }

  let credential: Credential | null;
  try {
    credential = await navigator.credentials.get({ publicKey });
  } catch (err) {
    throw normalizeWebAuthnError(err, "Unable to sign in with passkey.");
  }

  if (!credential || credential.type !== "public-key") {
    throw new WebAuthnError("No passkey assertion was returned.");
  }

  const pk = credential as PublicKeyCredential;
  const response = pk.response as AuthenticatorAssertionResponse;
  const serializedResponse: Record<string, unknown> = {
    clientDataJSON: bufferToBase64Url(response.clientDataJSON),
    authenticatorData: bufferToBase64Url(response.authenticatorData),
    signature: bufferToBase64Url(response.signature),
  };
  if (response.userHandle && response.userHandle.byteLength > 0) {
    serializedResponse.userHandle = bufferToBase64Url(response.userHandle);
  }

  const out: Record<string, unknown> = {
    id: pk.id,
    rawId: bufferToBase64Url(pk.rawId),
    type: pk.type,
    clientExtensionResults:
      typeof pk.getClientExtensionResults === "function" ? pk.getClientExtensionResults() : {},
    response: serializedResponse,
  };
  if (pk.authenticatorAttachment) {
    out.authenticatorAttachment = pk.authenticatorAttachment;
  }
  return out;
}
