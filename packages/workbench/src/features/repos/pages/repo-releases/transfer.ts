import { sha256 } from '@noble/hashes/sha2.js';
import { bytesToHex } from '@noble/hashes/utils.js';

// The digest must precede the body. Keep only one chunk in memory before streaming the File.
export async function fileDigest(file: File, progress: (bytes: number) => void) {
  const hash = sha256.create();
  const chunk = 1024 * 1024;
  for (let i = 0; i < file.size; i += chunk) {
    hash.update(new Uint8Array(await file.slice(i, i + chunk).arrayBuffer()));
    progress(Math.min(i + chunk, file.size));
  }
  return bytesToHex(hash.digest());
}

// Browser fetch has no upload progress event. Keep SDK URL, headers and error handling intact.
export function uploadTransport(file: File, progress: (sent: number) => void): typeof fetch {
  return async (input) => {
    if (!(input instanceof Request)) throw new TypeError('Expected SDK request');
    input.signal.throwIfAborted();
    return new Promise<Response>((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open(input.method, input.url);
      xhr.withCredentials = input.credentials === 'include';
      for (const [key, value] of input.headers) xhr.setRequestHeader(key, value);
      xhr.upload.onprogress = (e) => progress(e.loaded);
      const abort = () => xhr.abort();
      input.signal.addEventListener('abort', abort, { once: true });
      xhr.onloadend = () => input.signal.removeEventListener('abort', abort);
      xhr.onabort = () => reject(new DOMException('Aborted', 'AbortError'));
      xhr.onerror = () => reject(new TypeError('Attachment upload failed'));
      xhr.onload = () =>
        resolve(
          new Response(xhr.responseText, {
            status: xhr.status,
            headers: {
              'content-type': xhr.getResponseHeader('content-type') ?? 'application/json',
            },
          }),
        );
      xhr.send(file);
    });
  };
}
