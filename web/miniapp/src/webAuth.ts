const DB_NAME = 'q05-web';
const DB_VERSION = 1;
const STORE = 'device';
const KEY_ID = 'keypair';

type StoredKeys = {
  publicKey: CryptoKey;
  privateKey: CryptoKey;
};

let memory: StoredKeys | null = null;
let cachedProof: { challenge: string; sig: string; until: number } | null = null;
let proofInflight: Promise<{ challenge: string; sig: string } | null> | null = null;

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE)) db.createObjectStore(STORE);
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('IndexedDB'));
  });
}

async function idbGet(): Promise<StoredKeys | null> {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE, 'readonly');
    const req = tx.objectStore(STORE).get(KEY_ID);
    req.onsuccess = () => {
      const value = req.result as StoredKeys | undefined;
      resolve(value?.privateKey && value?.publicKey ? value : null);
    };
    req.onerror = () => reject(req.error ?? new Error('IndexedDB get'));
  });
}

async function idbPut(keys: StoredKeys): Promise<void> {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(STORE, 'readwrite');
    tx.objectStore(STORE).put(keys, KEY_ID);
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error ?? new Error('IndexedDB put'));
  });
}

async function createKeys(): Promise<StoredKeys> {
  const pair = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve: 'P-256' }, false, [
    'sign',
    'verify',
  ]);
  const keys = { publicKey: pair.publicKey, privateKey: pair.privateKey };
  await idbPut(keys);
  memory = keys;
  cachedProof = null;
  return keys;
}

export async function loadOrCreateKeys(): Promise<StoredKeys> {
  if (memory) return memory;
  const existing = await idbGet();
  if (existing) {
    memory = existing;
    return existing;
  }
  return createKeys();
}

export async function exportPublicKeySPKI(): Promise<string> {
  const keys = await loadOrCreateKeys();
  const raw = await crypto.subtle.exportKey('spki', keys.publicKey);
  const bytes = new Uint8Array(raw);
  let bin = '';
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

export async function signChallenge(challenge: string): Promise<string> {
  const keys = await loadOrCreateKeys();
  const sig = await crypto.subtle.sign(
    { name: 'ECDSA', hash: 'SHA-256' },
    keys.privateKey,
    new TextEncoder().encode(challenge),
  );
  const bytes = new Uint8Array(sig);
  let bin = '';
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}

export async function ensureWebSession(): Promise<{ id: string; name: string; expires: number }> {
  const pubkey = await exportPublicKeySPKI();
  const res = await fetch('/app/web/register', {
    method: 'POST',
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      'X-Q05-Platform': 'web',
    },
    body: JSON.stringify({ pubkey }),
  });
  const body = (await res.json().catch(() => ({}))) as {
    id?: string;
    name?: string;
    expires?: number;
    error?: string;
  };
  if (!res.ok) {
    throw new Error(body.error || 'register');
  }
  cachedProof = null;
  return {
    id: body.id ?? '',
    name: body.name ?? '',
    expires: body.expires ?? 0,
  };
}

async function requestChallenge(): Promise<Response> {
  return fetch('/app/web/challenge', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'X-Q05-Platform': 'web' },
  });
}

async function fetchWebProof(): Promise<{ challenge: string; sig: string } | null> {
  const now = Date.now();
  if (cachedProof && cachedProof.until > now + 15_000) {
    return { challenge: cachedProof.challenge, sig: cachedProof.sig };
  }
  let res = await requestChallenge();
  // Cookie/session can go stale while IndexedDB keys remain — renew silently.
  if (res.status === 401) {
    cachedProof = null;
    try {
      await ensureWebSession();
    } catch {
      return null;
    }
    res = await requestChallenge();
  }
  if (!res.ok) {
    cachedProof = null;
    return null;
  }
  const body = (await res.json()) as { challenge?: string; expires?: number };
  if (!body.challenge) return null;
  const sig = await signChallenge(body.challenge);
  cachedProof = {
    challenge: body.challenge,
    sig,
    until: (body.expires ?? Math.floor(now / 1000) + 300) * 1000,
  };
  return { challenge: body.challenge, sig };
}

export async function refreshWebProof(): Promise<{ challenge: string; sig: string } | null> {
  const now = Date.now();
  if (cachedProof && cachedProof.until > now + 15_000) {
    return { challenge: cachedProof.challenge, sig: cachedProof.sig };
  }
  // Parallel /app/api/* calls must share one challenge — the server keeps only the latest.
  if (!proofInflight) {
    proofInflight = fetchWebProof().finally(() => {
      proofInflight = null;
    });
  }
  return proofInflight;
}

export function clearWebProofCache() {
  cachedProof = null;
}
