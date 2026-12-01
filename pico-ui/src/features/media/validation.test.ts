import { describe, expect, it } from "vitest"

import {
  MAX_MEDIA_BYTES,
  expiryISO,
  extensionForFile,
  extensionFromContentType,
  extensionFromName,
  normalizeMediaTags,
  validateMediaMetadata,
  validateUploadForm,
} from "@/features/media/validation"

function file(name: string, type = "", size = 10): File {
  const value = new Uint8Array(size)
  return new File([value], name, { type })
}

describe("media extension detection", () => {
  it("reads the final extension from a file name", () => {
    expect(extensionFromName("launch.mp4")).toBe("mp4")
    expect(extensionFromName("archive.tar.gz")).toBe("gz")
    expect(extensionFromName("FILE.HTML")).toBe("html")
    expect(extensionFromName("no-extension")).toBeUndefined()
    expect(extensionFromName(".env")).toBeUndefined()
  })

  it("falls back to the MIME subtype", () => {
    expect(extensionFromContentType("image/svg+xml")).toBe("svg")
    expect(extensionFromContentType("video/mp4")).toBe("mp4")
    expect(extensionFromContentType("application/javascript")).toBe("js")
    expect(extensionFromContentType("text/plain")).toBe("txt")
    expect(extensionFromContentType("application/octet-stream")).toBeUndefined()
  })

  it("uses the name first and the content type second", () => {
    expect(extensionForFile(file("clip.mp4", "video/mp4"))).toBe("mp4")
    expect(extensionForFile(file("clip", "text/html"))).toBe("html")
    expect(extensionForFile(file("clip", ""))).toBe("bin")
  })
})

describe("media tags", () => {
  it("lowercases, deduplicates, and always includes the extension", () => {
    expect(normalizeMediaTags([" Video ", "MP4", "video"], "mp4")).toEqual([
      "mp4",
      "video",
    ])
  })

  it("allows metadata with only the extension tag", () => {
    expect(
      validateMediaMetadata({
        name: "clip.mp4",
        tags: ["mp4"],
        temporary: false,
        expiresAtLocal: "",
      })
    ).toEqual({})
  })
})

describe("upload validation", () => {
  it("accepts a valid permanent upload", () => {
    expect(
      validateUploadForm({
        file: file("clip.mp4", "video/mp4"),
        name: "Clip",
        tags: ["mp4", "video"],
        temporary: false,
        expiresAtLocal: "",
      })
    ).toEqual({})
  })

  it("requires a file and name", () => {
    expect(
      validateUploadForm({
        file: null,
        name: "",
        tags: [],
        temporary: false,
        expiresAtLocal: "",
      })
    ).toMatchObject({
      file: "Choose a file to upload.",
      name: "Enter a name.",
    })
  })

  it("rejects a file over the limit", () => {
    const big = file("big.bin", "application/octet-stream")
    Object.defineProperty(big, "size", {
      value: MAX_MEDIA_BYTES + 1,
      configurable: true,
    })

    expect(
      validateUploadForm({
        file: big,
        name: "Big",
        tags: ["bin"],
        temporary: false,
        expiresAtLocal: "",
      }).file
    ).toBe("Media files must be 1 GiB or smaller.")
  })

  it("requires a future expiry for temporary media", () => {
    expect(
      validateUploadForm({
        file: file("clip.mp4", "video/mp4"),
        name: "Clip",
        tags: ["mp4"],
        temporary: true,
        expiresAtLocal: "2020-01-01T00:00",
      }).expiresAt
    ).toBe("Expiry must be in the future.")
  })

  it("converts permanent and temporary expiry", () => {
    expect(expiryISO(false, "2027-01-01T00:00")).toBeNull()
    const expiry = expiryISO(true, "2027-01-01T00:00")
    expect(expiry).not.toBeNull()
    expect(new Date(expiry ?? "").getTime()).toBeGreaterThan(Date.now())
  })
})
