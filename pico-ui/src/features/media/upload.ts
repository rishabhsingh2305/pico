export type UploadProgress = {
  loaded: number
  total: number
}

export class MediaUploadError extends Error {
  readonly status: number

  constructor(status: number, message = "Media upload failed") {
    super(message)
    this.name = "MediaUploadError"
    this.status = status
  }
}

type UploadFileOptions = {
  url: string
  headers: Record<string, string>
  file: File
  onProgress?: (progress: UploadProgress) => void
  signal?: AbortSignal
}

const FORBIDDEN_UPLOAD_HEADERS = new Set(["content-length", "host"])

export function uploadHeaders(
  headers: Record<string, string>
): Array<[string, string]> {
  return Object.entries(headers).filter(
    ([name]) => !FORBIDDEN_UPLOAD_HEADERS.has(name.toLowerCase())
  )
}

/**
 * Sends the file directly to the storage provider with XMLHttpRequest so the
 * dialog can show real upload progress. The presigned URL carries its own
 * authorization; never add the application's Authorization header here.
 */
export function uploadFileToStorage({
  url,
  headers,
  file,
  onProgress,
  signal,
}: UploadFileOptions): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(abortError())
      return
    }

    const xhr = new XMLHttpRequest()
    let settled = false

    function cleanup() {
      signal?.removeEventListener("abort", handleAbort)
    }

    function finish(callback: () => void) {
      if (settled) {
        return
      }
      settled = true
      cleanup()
      callback()
    }

    function handleAbort() {
      xhr.abort()
    }

    xhr.open("PUT", url, true)
    xhr.withCredentials = false

    for (const [name, value] of uploadHeaders(headers)) {
      xhr.setRequestHeader(name, value)
    }

    if (xhr.upload) {
      xhr.upload.onprogress = (event) => {
        onProgress?.({
          loaded: event.loaded,
          total: event.lengthComputable ? event.total : file.size,
        })
      }
    }

    xhr.onload = () => {
      finish(() => {
        if (xhr.status >= 200 && xhr.status < 300) {
          onProgress?.({ loaded: file.size, total: file.size })
          resolve()
          return
        }
        reject(new MediaUploadError(xhr.status))
      })
    }

    xhr.onerror = () => {
      finish(() => reject(new MediaUploadError(0)))
    }

    xhr.onabort = () => {
      finish(() => reject(abortError()))
    }

    signal?.addEventListener("abort", handleAbort, { once: true })
    onProgress?.({ loaded: 0, total: file.size })
    xhr.send(file)
  })
}

function abortError(): Error {
  const error = new Error("Upload aborted")
  error.name = "AbortError"
  return error
}
