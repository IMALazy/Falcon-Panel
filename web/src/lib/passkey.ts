// Passkeys: the browser keeps a key for this address, and proves it has it.

const text = (b: ArrayBuffer | null) =>
  btoa(String.fromCharCode(...new Uint8Array(b ?? new ArrayBuffer(0))))
    .replaceAll("+", "-")
    .replaceAll("/", "_")
    .replaceAll("=", "");
const raw = (s: string) => Uint8Array.from(atob(s.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

// Browsers only offer them on an encrypted page, and never for a bare IP.
export const passkeys = () => isSecureContext && "PublicKeyCredential" in window && !/^[\d.]+$|:/.test(location.hostname);

export interface NewPasskey {
  challenge: string;
  host: string;
  username: string;
  user: string;
  have: string[];
}

export async function make(q: NewPasskey) {
  const c = (await navigator.credentials.create({
    publicKey: {
      challenge: raw(q.challenge),
      rp: { id: q.host, name: "Falcon" },
      user: { id: raw(q.user), name: q.username, displayName: q.username },
      pubKeyCredParams: [
        { type: "public-key", alg: -7 },
        { type: "public-key", alg: -8 },
        { type: "public-key", alg: -257 },
      ],
      excludeCredentials: q.have.map((id) => ({ type: "public-key" as const, id: raw(id) })),
      authenticatorSelection: { residentKey: "required", userVerification: "required" },
    },
  })) as PublicKeyCredential;
  const r = c.response as AuthenticatorAttestationResponse;
  return { credential: text(c.rawId), client: text(r.clientDataJSON), data: text(r.getAuthenticatorData()), key: text(r.getPublicKey()) };
}

export async function use(q: { challenge: string; host: string }) {
  const c = (await navigator.credentials.get({ publicKey: { challenge: raw(q.challenge), rpId: q.host, userVerification: "required" } })) as PublicKeyCredential;
  const r = c.response as AuthenticatorAssertionResponse;
  return { credential: text(c.rawId), client: text(r.clientDataJSON), data: text(r.authenticatorData), signature: text(r.signature) };
}

// The browser says NotAllowedError both for "no" and for "too late".
export const refused = (e: unknown) => e instanceof DOMException && (e.name === "NotAllowedError" || e.name === "AbortError");
