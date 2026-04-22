// Obvilys client-side crypto — AES-256-GCM chunked encryption via Web Crypto API
// Chunk format: [12-byte IV][ciphertext][16-byte GCM tag]  (GCM tag is appended by SubtleCrypto)

const CHUNK_SIZE = 65536; // 64 KB default

async function generateKey() {
  return crypto.subtle.generateKey(
    { name: 'AES-GCM', length: 256 },
    true,
    ['encrypt', 'decrypt']
  );
}

async function exportKey(key) {
  const raw = await crypto.subtle.exportKey('raw', key);
  return bufToBase64url(raw);
}

async function importKey(encoded) {
  const raw = base64urlToBuf(encoded);
  return crypto.subtle.importKey('raw', raw, { name: 'AES-GCM', length: 256 }, true, ['encrypt', 'decrypt']);
}

// Encrypt a Blob into an encrypted Blob of concatenated chunks.
// Returns a Blob (not ArrayBuffer) to avoid an extra full-file copy in memory.
async function encryptChunked(blob, key, chunkSize = CHUNK_SIZE, onProgress) {
  const parts = [];
  let offset = 0;
  let done = 0;
  const total = blob.size;

  while (offset < total) {
    const slice = blob.slice(offset, offset + chunkSize);
    const plain = await slice.arrayBuffer();
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const cipher = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, plain);
    parts.push(iv.buffer);
    parts.push(cipher);
    offset += chunkSize;
    done = Math.min(offset, total);
    if (onProgress) onProgress(done / total);
  }

  return new Blob(parts, { type: 'application/octet-stream' });
}

// Decrypt an ArrayBuffer produced by encryptChunked back to a Blob.
async function decryptChunked(buf, key, chunkSize = CHUNK_SIZE, mimeType = 'application/octet-stream', onProgress) {
  const parts = [];
  let offset = 0;
  const encChunkSize = 12 + chunkSize + 16; // IV + data + GCM tag
  const total = buf.byteLength;

  while (offset < total) {
    // Last chunk may be shorter
    const iv = new Uint8Array(buf, offset, 12);
    const remaining = total - offset - 12;
    const cipherLen = Math.min(chunkSize + 16, remaining);
    const cipher = new Uint8Array(buf, offset + 12, cipherLen);
    const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, cipher);
    parts.push(plain);
    offset += 12 + cipherLen;
    if (onProgress) onProgress(offset / total);
  }

  return new Blob(parts, { type: mimeType });
}

// Stream-decrypt a fetch Response body without buffering the full ciphertext.
// Processes encrypted chunks (12-byte IV + data + 16-byte GCM tag) as
// network data arrives using a carry buffer to handle chunk boundary splits.
// Returns an array of decrypted ArrayBuffers; pass to new Blob(parts, {type}).
async function decryptStream(responseBody, key, chunkSize, contentLength, onProgress) {
  const encChunkSize = 12 + chunkSize + 16;
  const reader = responseBody.getReader();
  const parts = [];
  let carry = new Uint8Array(0);
  let received = 0;

  while (true) {
    const { done, value } = await reader.read();

    let chunk;
    if (done) {
      chunk = carry;
    } else {
      received += value.length;
      if (onProgress && contentLength > 0) onProgress(received / contentLength);
      const merged = new Uint8Array(carry.length + value.length);
      merged.set(carry, 0);
      merged.set(value, carry.length);
      chunk = merged;
    }

    let offset = 0;
    if (done) {
      // Final chunk is smaller than encChunkSize; minimum valid = 12 IV + 1 data + 16 tag
      if (chunk.length >= 29) {
        const iv = chunk.slice(0, 12);
        const cipher = chunk.slice(12);
        const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, cipher);
        parts.push(plain);
      }
      break;
    } else {
      while (offset + encChunkSize <= chunk.length) {
        const iv = chunk.slice(offset, offset + 12);
        const cipher = chunk.slice(offset + 12, offset + encChunkSize);
        const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, cipher);
        parts.push(plain);
        offset += encChunkSize;
      }
      carry = chunk.slice(offset);
    }
  }

  return parts;
}

// Encrypt JSON metadata (filename, MIME type, size) with the same key.
async function encryptMeta(meta, key) {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  const plain = new TextEncoder().encode(JSON.stringify(meta));
  const cipher = await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, plain);
  const out = new Uint8Array(12 + cipher.byteLength);
  out.set(iv, 0);
  out.set(new Uint8Array(cipher), 12);
  return bufToBase64url(out.buffer);
}

// Decrypt metadata previously encrypted with encryptMeta.
async function decryptMeta(encoded, key) {
  const buf = base64urlToBuf(encoded);
  const iv = new Uint8Array(buf, 0, 12);
  const cipher = new Uint8Array(buf, 12);
  const plain = await crypto.subtle.decrypt({ name: 'AES-GCM', iv }, key, cipher);
  return JSON.parse(new TextDecoder().decode(plain));
}

// Derive key from base secret + optional password using HKDF over PBKDF2.
// If no password, just use the raw secret key.
async function deriveKey(secretEncoded, password, saltEncoded) {
  if (!password) {
    return importKey(secretEncoded);
  }

  const salt = base64urlToBuf(saltEncoded);
  const passKey = await crypto.subtle.importKey(
    'raw', new TextEncoder().encode(password), 'PBKDF2', false, ['deriveBits']
  );
  const passBits = await crypto.subtle.deriveBits(
    { name: 'PBKDF2', salt, iterations: 200000, hash: 'SHA-256' },
    passKey, 256
  );

  const secretBuf = base64urlToBuf(secretEncoded);
  const combined = new Uint8Array(secretBuf.byteLength + passBits.byteLength);
  combined.set(new Uint8Array(secretBuf), 0);
  combined.set(new Uint8Array(passBits), secretBuf.byteLength);

  const hkdfKey = await crypto.subtle.importKey('raw', combined, 'HKDF', false, ['deriveKey']);
  return crypto.subtle.deriveKey(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: new TextEncoder().encode('obvilys-file-key') },
    hkdfKey,
    { name: 'AES-GCM', length: 256 },
    true,
    ['encrypt', 'decrypt']
  );
}

// Derive key from password + salt only (no base secret needed).
// Used for password-protected chat rooms where the password IS the key material.
async function deriveKeyFromPassword(password, saltEncoded) {
  const salt = base64urlToBuf(saltEncoded);
  const passKey = await crypto.subtle.importKey(
    'raw', new TextEncoder().encode(password), 'PBKDF2', false, ['deriveBits']
  );
  const passBits = await crypto.subtle.deriveBits(
    { name: 'PBKDF2', salt, iterations: 200000, hash: 'SHA-256' },
    passKey, 256
  );

  const hkdfKey = await crypto.subtle.importKey('raw', passBits, 'HKDF', false, ['deriveKey']);
  return crypto.subtle.deriveKey(
    { name: 'HKDF', hash: 'SHA-256', salt: new Uint8Array(0), info: new TextEncoder().encode('obvilys-chat-key') },
    hkdfKey,
    { name: 'AES-GCM', length: 256 },
    true,
    ['encrypt', 'decrypt']
  );
}

// Generate random salt for PBKDF2 (base64url encoded).
function generateSalt() {
  return bufToBase64url(crypto.getRandomValues(new Uint8Array(16)).buffer);
}

// Hash the auth key (derived key bytes) for server-side password verification.
async function hashAuthKey(keyEncoded) {
  const buf = base64urlToBuf(keyEncoded);
  const hash = await crypto.subtle.digest('SHA-256', buf);
  return bufToBase64url(hash);
}

// ---- Utility ----

function bufToBase64url(buf) {
  const bytes = new Uint8Array(buf);
  let str = '';
  for (const b of bytes) str += String.fromCharCode(b);
  return btoa(str).replace(/\+/g, '-').replace(/\//g, '_').replace(/=/g, '');
}

function base64urlToBuf(str) {
  const padded = str.replace(/-/g, '+').replace(/_/g, '/');
  const pad = (4 - padded.length % 4) % 4;
  const b64 = padded + '='.repeat(pad);
  const raw = atob(b64);
  const buf = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) buf[i] = raw.charCodeAt(i);
  return buf.buffer;
}

function concatBuffers(bufs) {
  // Accept both ArrayBuffer and TypedArray (e.g. Uint8Array chunks from ReadableStream).
  // Use the correct byteOffset/byteLength when the view is a slice of a larger buffer.
  const views = bufs.map(b =>
    ArrayBuffer.isView(b)
      ? new Uint8Array(b.buffer, b.byteOffset, b.byteLength)
      : new Uint8Array(b)
  );
  const total = views.reduce((s, v) => s + v.byteLength, 0);
  const out = new Uint8Array(total);
  let off = 0;
  for (const v of views) {
    out.set(v, off);
    off += v.byteLength;
  }
  return out.buffer;
}

function formatBytes(n) {
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB';
  if (n < 1024 * 1024 * 1024) return (n / 1024 / 1024).toFixed(1) + ' MB';
  return (n / 1024 / 1024 / 1024).toFixed(2) + ' GB';
}
