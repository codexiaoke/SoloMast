import type { GitBlob, GitWebCommitRequest } from '@solomast/api-client';
export interface Draft {
  kind: 'create' | 'update' | 'delete' | 'upload';
  head?: string;
  path: string;
  blob?: GitBlob;
}
export function webCommit(
  draft: Draft,
  branch: string,
  path: string,
  content: string,
  message: string,
): GitWebCommitRequest {
  // Textareas normalize line endings. Preserve CRLF files so a small edit stays reviewable.
  const original = draft.blob?.content;
  const crlf = original?.includes('\r\n') && !/(^|[^\r])\n/.test(original);
  const encoded = crlf ? content.replace(/\r?\n/g, '\r\n') : content;
  return {
    branch,
    expectedHeadOid: draft.head,
    message,
    operations: [
      {
        kind: draft.kind === 'upload' ? 'create' : draft.kind,
        path,
        expectedBlobOid: draft.blob?.oid,
        ...(draft.kind === 'delete'
          ? {}
          : { content: encoded, encoding: draft.kind === 'upload' ? 'base64' : 'utf-8' }),
      },
    ],
  };
}

export function readUpload(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '');
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });
}
