import { afterEach, describe, expect, it, vi } from "vitest"

import {
  completeMedia,
  createMedia,
  deleteMedia,
  listMedia,
  startMediaUpload,
  updateMedia,
} from "@/features/media/api"

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => (body === undefined ? "" : JSON.stringify(body)),
  } as Response
}

function request(fetchMock: ReturnType<typeof vi.fn>, index: number) {
  const [url, init] = fetchMock.mock.calls[index] as [string, RequestInit]
  return { url, init }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("media API", () => {
  it("serializes list filters and pagination", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ items: [], nextOffset: null }))
    vi.stubGlobal("fetch", fetchMock)

    await listMedia("org-1", ["mp4", "video"], 20)

    const { url, init } = request(fetchMock, 0)
    expect(url).toBe(
      "/api/orgs/org-1/media?orgId=org-1&tags=mp4%2Cvideo&limit=20&offset=20"
    )
    expect(init.method).toBe("GET")
  })

  it("creates, uploads, completes, updates, and deletes", async () => {
    const media = {
      id: "media-1",
      orgId: "org-1",
      userId: "user-1",
      name: "clip.mp4",
      contentType: "video/mp4",
      size: 5,
      status: "pending",
      expiresAt: null,
      permanent: true,
      tags: ["mp4"],
      url: "",
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-01-01T00:00:00Z",
    }
    const upload = {
      url: "https://storage.example.com/upload",
      method: "PUT",
      headers: { "Content-Type": "video/mp4" },
      expiresAt: "2026-01-01T00:15:00Z",
    }

    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ media, upload }, 201))
      .mockResolvedValueOnce(jsonResponse({ media, upload }))
      .mockResolvedValueOnce(
        jsonResponse({
          ...media,
          status: "ready",
          url: "https://media.example.com/clip.mp4",
        })
      )
      .mockResolvedValueOnce(jsonResponse({ ...media, name: "Renamed" }))
      .mockResolvedValueOnce(jsonResponse(undefined, 204))
    vi.stubGlobal("fetch", fetchMock)

    const created = await createMedia("org-1", {
      name: "clip.mp4",
      contentType: "video/mp4",
      size: 5,
      tags: ["mp4"],
      expiresAt: null,
    })
    expect(created.upload).toEqual(upload)

    await startMediaUpload("org-1", "media-1", {
      contentType: "video/mp4",
      size: 5,
    })
    await completeMedia("org-1", "media-1")
    await updateMedia("org-1", "media-1", { name: "Renamed", expiresAt: null })
    await deleteMedia("org-1", "media-1")

    const createRequest = request(fetchMock, 0)
    expect(createRequest.url).toBe("/api/orgs/org-1/media?orgId=org-1")
    expect(createRequest.init.method).toBe("POST")
    expect(JSON.parse(String(createRequest.init.body))).toEqual({
      name: "clip.mp4",
      contentType: "video/mp4",
      size: 5,
      tags: ["mp4"],
      expiresAt: null,
    })

    const startRequest = request(fetchMock, 1)
    expect(startRequest.url).toBe(
      "/api/orgs/org-1/media/media-1/upload?orgId=org-1"
    )
    expect(startRequest.init.method).toBe("POST")

    const completeRequest = request(fetchMock, 2)
    expect(completeRequest.url).toBe(
      "/api/orgs/org-1/media/media-1/complete?orgId=org-1"
    )
    expect(completeRequest.init.method).toBe("POST")

    const updateRequest = request(fetchMock, 3)
    expect(updateRequest.init.method).toBe("PATCH")
    expect(JSON.parse(String(updateRequest.init.body))).toEqual({
      name: "Renamed",
      expiresAt: null,
    })

    const deleteRequest = request(fetchMock, 4)
    expect(deleteRequest.init.method).toBe("DELETE")
  })
})
