import { accountHeaders, deviceID } from './account';
import { appFetch, appPlatform } from './platform';

function b64url(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let bin = '';
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function bufFromB64url(value: string): ArrayBuffer {
  const pad = '='.repeat((4 - (value.length % 4)) % 4);
  const b64 = (value + pad).replace(/-/g, '+').replace(/_/g, '/');
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

function userIDBuffer(raw: string): ArrayBuffer {
  // Server uses EncodeUserIDAsString: user.id is a plain UTF-8 string in JSON.
  return new TextEncoder().encode(raw).buffer;
}

type CreationJSON = {
  challenge: string;
  rp: PublicKeyCredentialCreationOptions['rp'];
  user: { id: string; name: string; displayName: string };
  pubKeyCredParams: PublicKeyCredentialCreationOptions['pubKeyCredParams'];
  timeout?: number;
  excludeCredentials?: Array<{ id: string; type: PublicKeyCredentialType; transports?: AuthenticatorTransport[] }>;
  authenticatorSelection?: AuthenticatorSelectionCriteria;
  attestation?: AttestationConveyancePreference;
  extensions?: AuthenticationExtensionsClientInputs;
};

type RequestJSON = {
  challenge: string;
  timeout?: number;
  rpId?: string;
  allowCredentials?: Array<{ id: string; type: PublicKeyCredentialType; transports?: AuthenticatorTransport[] }>;
  userVerification?: UserVerificationRequirement;
  extensions?: AuthenticationExtensionsClientInputs;
};

function decodeCreateOptions(raw: CreationJSON): PublicKeyCredentialCreationOptions {
  return {
    challenge: bufFromB64url(raw.challenge),
    rp: raw.rp,
    user: {
      id: userIDBuffer(raw.user.id),
      name: raw.user.name,
      displayName: raw.user.displayName,
    },
    pubKeyCredParams: raw.pubKeyCredParams,
    timeout: raw.timeout,
    excludeCredentials: raw.excludeCredentials?.map((c) => ({
      id: bufFromB64url(c.id),
      type: c.type,
      transports: c.transports,
    })),
    authenticatorSelection: raw.authenticatorSelection,
    attestation: raw.attestation,
    extensions: raw.extensions,
  };
}

function decodeRequestOptions(raw: RequestJSON): PublicKeyCredentialRequestOptions {
  return {
    challenge: bufFromB64url(raw.challenge),
    timeout: raw.timeout,
    rpId: raw.rpId,
    allowCredentials: raw.allowCredentials?.map((c) => ({
      id: bufFromB64url(c.id),
      type: c.type,
      transports: c.transports,
    })),
    userVerification: raw.userVerification,
    extensions: raw.extensions,
  };
}

function credentialJSON(cred: PublicKeyCredential): Record<string, unknown> {
  const response = cred.response;
  if (response instanceof AuthenticatorAttestationResponse) {
    return {
      id: cred.id,
      rawId: b64url(cred.rawId),
      type: cred.type,
      response: {
        clientDataJSON: b64url(response.clientDataJSON),
        attestationObject: b64url(response.attestationObject),
      },
      clientExtensionResults: cred.getClientExtensionResults(),
    };
  }
  const assertion = response as AuthenticatorAssertionResponse;
  return {
    id: cred.id,
    rawId: b64url(cred.rawId),
    type: cred.type,
    response: {
      clientDataJSON: b64url(assertion.clientDataJSON),
      authenticatorData: b64url(assertion.authenticatorData),
      signature: b64url(assertion.signature),
      userHandle: assertion.userHandle ? b64url(assertion.userHandle) : null,
    },
    clientExtensionResults: cred.getClientExtensionResults(),
  };
}

function errText(err: unknown): string {
  if (err instanceof DOMException) {
    if (err.name === 'NotAllowedError') return 'Биометрия отменена или недоступна';
    if (err.name === 'InvalidStateError') return 'Биометрия уже настроена на этом устройстве';
    if (err.name === 'NotSupportedError') return 'Устройство не поддерживает биометрию в PWA';
    return err.message || err.name;
  }
  if (err instanceof Error && err.message) return err.message;
  return 'Не удалось включить биометрию';
}

export function bioSupported(): boolean {
  return (
    appPlatform === 'web' &&
    typeof window !== 'undefined' &&
    !!window.PublicKeyCredential &&
    typeof navigator.credentials?.create === 'function'
  );
}

export async function registerBiometrics(pin?: string): Promise<{ ok: boolean; error?: string }> {
  if (!bioSupported()) return { ok: false, error: 'Биометрия недоступна в этом браузере' };
  try {
    const begin = await appFetch('/app/api/account/webauthn/register/begin', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...accountHeaders() },
      body: JSON.stringify(pin ? { pin } : {}),
    });
    if (!begin.ok) {
      const text = (await begin.text().catch(() => '')).trim();
      if (begin.status === 401) return { ok: false, error: 'Неверный пароль' };
      return { ok: false, error: text || 'Сервер отклонил регистрацию биометрии' };
    }
    const options = (await begin.json()) as { publicKey: CreationJSON };
    if (!options.publicKey?.challenge) {
      return { ok: false, error: 'Сервер вернул пустые параметры биометрии' };
    }
    const cred = (await navigator.credentials.create({
      publicKey: decodeCreateOptions(options.publicKey),
    })) as PublicKeyCredential | null;
    if (!cred) return { ok: false, error: 'Биометрия отменена' };
    const finish = await appFetch('/app/api/account/webauthn/register/finish', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...accountHeaders() },
      body: JSON.stringify(credentialJSON(cred)),
    });
    if (!finish.ok) {
      const text = (await finish.text().catch(() => '')).trim();
      return { ok: false, error: text || 'Не удалось сохранить биометрию' };
    }
    return { ok: true };
  } catch (err) {
    return { ok: false, error: errText(err) };
  }
}

export async function unlockWithBiometrics(): Promise<{ ok: boolean; grant?: string; lock_for?: number; error?: string }> {
  if (!bioSupported()) return { ok: false, error: 'Биометрия недоступна' };
  try {
    const begin = await appFetch('/app/api/account/webauthn/login/begin', {
      method: 'POST',
      headers: { 'X-Q05-Device': deviceID(), ...accountHeaders() },
    });
    if (begin.status === 404) return { ok: false, error: 'Биометрия не настроена' };
    const beginBody = (await begin.json().catch(() => ({}))) as {
      publicKey?: RequestJSON;
      ok?: boolean;
      lock_for?: number;
    };
    if (!begin.ok) {
      if (typeof beginBody.lock_for === 'number') return { ok: false, lock_for: beginBody.lock_for };
      return { ok: false, error: 'Не удалось начать вход по биометрии' };
    }
    if (!beginBody.publicKey) return { ok: false, error: 'Пустые параметры входа' };
    const cred = (await navigator.credentials.get({
      publicKey: decodeRequestOptions(beginBody.publicKey),
    })) as PublicKeyCredential | null;
    if (!cred) return { ok: false, error: 'Биометрия отменена' };
    const finish = await appFetch('/app/api/account/webauthn/login/finish', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Q05-Device': deviceID(), ...accountHeaders() },
      body: JSON.stringify(credentialJSON(cred)),
    });
    const body = (await finish.json().catch(() => ({}))) as { ok?: boolean; grant?: string; lock_for?: number };
    if (!finish.ok || !body.ok) return { ok: false, lock_for: body.lock_for ?? 0, error: 'Биометрия не принята' };
    return { ok: true, grant: body.grant };
  } catch (err) {
    return { ok: false, error: errText(err) };
  }
}

export async function clearBiometrics(): Promise<void> {
  if (appPlatform !== 'web') return;
  await appFetch('/app/api/account/webauthn', {
    method: 'DELETE',
    headers: accountHeaders(),
  }).catch(() => {
    /* ignore */
  });
}
