import { afterEach, describe, expect, it, vi } from "vitest"

import {
  MediaUploadError,
  uploadFileToStorage,
  uploadHeaders,
} from "@/features/media/upload"

type ProgressHandler = ((event: ProgressEvent) => void) | null

class FakeXMLHttpRequest {
  static instances: FakeXMLHttpRequest[] = []

  upload: { onprogress: ProgressHandler } | null = { onprogress: null }
  status = 0
  withCredentials = true
  method = ""
  url = ""
  headers = new Map<string, string>()
  body: Document | XMLHttpRequestBodyInit | null = null
  onload: (() => void) | null = null
  onerror: (() => void) | null = null
  onabort: (() => void) | null = null

  constructor() {
    FakeXMLHttpRequest.instances.push(this)
  }

  open(method: string, url: string) {
    this.method = method
    this.url = url
  }

  setRequestHeader(name: string, value: string) {
    this.headers.set(name.toLowerCase(), value)
  }

  send(body: Document | XMLHttpRequestBodyInit | null) {
    this.body = body
  }

  abort() {
    this.onabort?.()
  }

  respond(status: number) {
    this.status = status
    this.onload?.()
  }

  reportProgress(loaded: number, total: number) {
    this.upload?.onprogress?.({
      loaded,
      total,
      lengthComputable: true,
    } as ProgressEvent)
  }
}

function file(): File {
  return new File(["hello"], "hello.txt", { type: "text/plain" })
}

afterEach(() => {
  FakeXMLHttpRequest.instances = []
  vi.unstubAllGlobals()
})

describe("uploadHeaders", () => {
  it("drops browser-controlled headers", () => {
    expect(
      uploadHeaders({
        "Content-Type": "text/plain",
        "Content-Length": "5",
        host: "storage.example.com",
        "X-Amz-Date": "20260101T000000Z",
      })
    ).toEqual([
      ["Content-Type", "text/plain"],
      ["X-Amz-Date", "20260101T000000Z"],
    ])
  })
})

describe("uploadFileToStorage", () => {
  it("PUTs the file with signed headers and reports progress", async () => {
    vi.stubGlobal("XMLHttpRequest", FakeXMLHttpRequest)
    const onProgress = vi.fn()

    const promise = uploadFileToStorage({
      url: "https://storage.example.com/upload",
      headers: {
        "Content-Type": "text/plain",
        "Content-Length": "5",
        host: "storage.example.com",
      },
      file: file(),
      onProgress,
    })

    const xhr = FakeXMLHttpRequest.instances[0]
    expect(xhr.method).toBe("PUT")
    expect(xhr.url).toBe("https://storage.example.com/upload")
    expect(xhr.withCredentials).toBe(false)
    expect(xhr.headers.get("content-type")).toBe("text/plain")
    expect(xhr.headers.has("content-length")).toBe(false)
    expect(xhr.headers.has("host")).toBe(false)
    expect(onProgress).toHaveBeenCalledWith({ loaded: 0, total: 5 })

    xhr.reportProgress(3, 5)
    expect(onProgress).toHaveBeenCalledWith({ loaded: 3, total: 5 })

    xhr.respond(200)
    await expect(promise).resolves.toBeUndefined()
    expect(onProgress).toHaveBeenCalledWith({ loaded: 5, total: 5 })
  })

  it("rejects storage failures with the status", async () => {
    vi.stubGlobal("XMLHttpRequest", FakeXMLHttpRequest)

    const promise = uploadFileToStorage({
      url: "https://storage.example.com/upload",
      headers: {},
      file: file(),
    })
    FakeXMLHttpRequest.instances[0].respond(403)

    await expect(promise).rejects.toEqual(
      expect.objectContaining({
        name: "MediaUploadError",
        status: 403,
      })
    )
  })

  it("rejects when the request is aborted", async () => {
    vi.stubGlobal("XMLHttpRequest", FakeXMLHttpRequest)
    const controller = new AbortController()

    const promise = uploadFileToStorage({
      url: "https://storage.example.com/upload",
      headers: {},
      file: file(),
      signal: controller.signal,
    })
    controller.abort()

    await expect(promise).rejects.toEqual(
      expect.objectContaining({ name: "AbortError" })
    )
    expect(MediaUploadError).toBeDefined()
  })
})
