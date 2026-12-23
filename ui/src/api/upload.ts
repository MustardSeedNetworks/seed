/** A file sent as the request body, with progress, which fetch() cannot report. */
export interface FileUpload {
  file: File;
  /** The fraction sent, 0 to 1. */
  onProgress: (sent: number) => void;
  signal: AbortSignal;
}

/**
 * Posts the file and resolves with the answer as a fetch Response, so the
 * client's refresh, step-up and error handling apply to it unchanged.
 */
export function sendFile(url: string, headers: Headers, upload: FileUpload): Promise<Response> {
  return new Promise((resolve, reject) => {
    const { file, onProgress, signal } = upload;
    if (signal.aborted) {
      reject(signal.reason);
      return;
    }
    const xhr = new XMLHttpRequest();
    const abort = (): void => xhr.abort();
    signal.addEventListener('abort', abort);
    xhr.onloadend = (): void => signal.removeEventListener('abort', abort);
    xhr.upload.onprogress = (e): void => {
      if (e.lengthComputable && e.total > 0) {
        onProgress(e.loaded / e.total);
      }
    };
    xhr.onload = (): void =>
      resolve(
        new Response(xhr.status === 204 ? null : xhr.responseText, {
          status: xhr.status,
          statusText: xhr.statusText,
        }),
      );
    // What fetch() rejects with when a request never got an answer.
    xhr.onerror = (): void => reject(new TypeError('Failed to fetch'));
    xhr.onabort = (): void => reject(signal.reason);
    xhr.open('POST', url);
    xhr.withCredentials = true;
    headers.forEach((value, name) => {
      xhr.setRequestHeader(name, value);
    });
    xhr.send(file);
  });
}
