import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { MemoryRouter, Route, Routes } from "react-router"
import { afterEach, describe, expect, it, vi } from "vitest"

import { RequireSession } from "@/features/auth/auth-provider"
import type { Session } from "@/features/auth/session"
import { OrgWorkspaceLayout } from "@/features/orgs/layouts/org-workspace-layout"
import { MediaPage } from "@/features/media/pages/media-page"
import type { Media } from "@/features/media/types"
import { uploadFileToStorage } from "@/features/media/upload"
import { AuthTestProvider } from "@/test/auth"

vi.mock("@/features/media/upload", () => ({
  uploadFileToStorage: vi.fn().mockResolvedValue(undefined),
  MediaUploadError: class MediaUploadError extends Error {},
}))

const session: Session = {
  userId: "user-1",
  email: "ada@example.com",
  orgs: { "org-1": ["*"] },
}

const org = {
  id: "org-1",
  name: "Acme",
  userId: "user-1",
  tags: ["team"],
  createdAt: "2026-01-01T00:00:00Z",
  updatedAt: "2026-01-01T00:00:00Z",
}

const launch: Media = {
  id: "media-1",
  orgId: "org-1",
  userId: "user-1",
  name: "launch.png",
  contentType: "image/png",
  size: 2048,
  status: "ready",
  expiresAt: null,
  permanent: true,
  tags: ["marketing", "png"],
  url: "https://media.example.com/media/org-1/launch.png",
  createdAt: "2026-11-20T10:00:00Z",
  updatedAt: "2026-11-20T10:00:00Z",
}

const clip: Media = {
  ...launch,
  id: "media-2",
  name: "clip.mp4",
  contentType: "video/mp4",
  size: 4096,
  status: "pending",
  expiresAt: "2027-01-01T00:00:00Z",
  permanent: false,
  tags: ["mp4", "video"],
  url: "",
}

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: async () => (body === undefined ? "" : JSON.stringify(body)),
  } as Response
}

function stubApi(initial: Media[] = []) {
  const media = [...initial]

  const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
    const url = new URL(String(input), "http://localhost")
    const method = init?.method ?? "GET"

    if (method === "GET" && url.pathname === "/api/orgs/org-1") {
      return jsonResponse(org)
    }

    if (method === "GET" && url.pathname === "/api/orgs/org-1/media") {
      const tags = (url.searchParams.get("tags") ?? "")
        .split(",")
        .filter((tag) => tag !== "")
      const limit = Number(url.searchParams.get("limit") ?? "20")
      const offset = Number(url.searchParams.get("offset") ?? "0")

      let filtered = media
      if (tags.length > 0) {
        filtered = filtered.filter((item) =>
          item.tags.some((tag) => tags.includes(tag))
        )
      }

      return jsonResponse({
        items: filtered.slice(offset, offset + limit),
        nextOffset: offset + limit < filtered.length ? offset + limit : null,
      })
    }

    if (method === "POST" && url.pathname === "/api/orgs/org-1/media") {
      const body = JSON.parse(String(init?.body)) as {
        name: string
        contentType: string
        size: number
        tags: string[]
        expiresAt: string | null
      }
      const created: Media = {
        ...launch,
        id: `media-created-${media.length + 1}`,
        name: body.name,
        contentType: body.contentType,
        size: body.size,
        status: "pending",
        expiresAt: body.expiresAt,
        permanent: body.expiresAt === null,
        tags: body.tags,
        url: "",
      }
      media.unshift(created)
      return jsonResponse(
        {
          media: created,
          upload: {
            url: "https://storage.example.com/upload",
            method: "PUT",
            headers: { "Content-Type": body.contentType },
            expiresAt: "2027-01-01T00:15:00Z",
          },
        },
        201
      )
    }

    if (method === "POST" && url.pathname.endsWith("/complete")) {
      const id = url.pathname.split("/").at(-2) ?? ""
      const item = media.find((entry) => entry.id === id)
      if (!item) {
        return jsonResponse({ error: "media not found" }, 404)
      }
      item.status = "ready"
      item.url = `https://media.example.com/media/org-1/${item.name}`
      return jsonResponse(item)
    }

    if (
      method === "DELETE" &&
      url.pathname.startsWith("/api/orgs/org-1/media/")
    ) {
      const id = url.pathname.split("/").pop() ?? ""
      const index = media.findIndex((item) => item.id === id)
      if (index >= 0) {
        media.splice(index, 1)
      }
      return jsonResponse(undefined, 204)
    }

    return jsonResponse({ error: "not found" }, 404)
  })

  vi.stubGlobal("fetch", fetchMock)
  return { fetchMock, media }
}

function renderMediaPage(initialSession: Session = session) {
  return render(
    <AuthTestProvider session={initialSession}>
      <MemoryRouter initialEntries={["/orgs/org-1/media"]}>
        <Routes>
          <Route element={<RequireSession />}>
            <Route path="/orgs/:orgId" element={<OrgWorkspaceLayout />}>
              <Route path="media" element={<MediaPage />} />
            </Route>
          </Route>
          <Route
            path="/orgs/:orgId"
            element={<div>Organization destination</div>}
          />
          <Route path="/login" element={<div>Login destination</div>} />
        </Routes>
      </MemoryRouter>
    </AuthTestProvider>
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("MediaPage", () => {
  it("loads the preview cards and pending state", async () => {
    stubApi([launch, clip])

    renderMediaPage()

    expect(
      await screen.findByRole("heading", { name: "Media" })
    ).toBeInTheDocument()
    expect(await screen.findByText("launch.png")).toBeInTheDocument()
    expect(screen.getByText("clip.mp4")).toBeInTheDocument()
    expect(screen.getByText(/Permanent/)).toBeInTheDocument()
    expect(screen.getAllByText("Pending").length).toBeGreaterThan(0)
    expect(screen.getByText("marketing")).toBeInTheDocument()
    expect(screen.getByText("video")).toBeInTheDocument()
  })

  it("filters by tag and keeps the extension tag visible", async () => {
    const { fetchMock } = stubApi([launch, clip])
    const user = userEvent.setup()

    renderMediaPage()

    await screen.findByText("launch.png")
    await user.type(screen.getByLabelText("Filter tags (any)"), "mp4{enter}")

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([url]) => String(url).includes("tags=mp4"))
      ).toBe(true)
    })
    expect(await screen.findByText("clip.mp4")).toBeInTheDocument()
    expect(screen.queryByText("launch.png")).not.toBeInTheDocument()
  })

  it("shows read-only actions for a media viewer", async () => {
    stubApi([launch])
    renderMediaPage({
      ...session,
      userId: "user-2",
      orgs: { "org-1": ["media.viewer"] },
    })

    await screen.findByText("launch.png")
    expect(
      screen.queryByRole("button", { name: /Upload media/i })
    ).not.toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "Copy URL for launch.png" })
    ).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Actions for launch.png" })
    ).not.toBeInTheDocument()
  })

  it("uploads a selected file and completes it", async () => {
    const { fetchMock } = stubApi([])
    const user = userEvent.setup()

    renderMediaPage()

    await screen.findByRole("heading", { name: "Media" })
    await user.click(screen.getByRole("button", { name: /Upload media/i }))
    const dialog = await screen.findByRole("dialog")

    const file = new File(["hello"], "clip.mp4", { type: "video/mp4" })
    await user.upload(within(dialog).getByLabelText("File"), file)
    await user.click(
      within(dialog).getByRole("button", { name: "Upload media" })
    )

    await waitFor(() => {
      expect(uploadFileToStorage).toHaveBeenCalledWith(
        expect.objectContaining({
          url: "https://storage.example.com/upload",
          file,
        })
      )
    })
    expect(
      fetchMock.mock.calls.some(
        ([url, init]) =>
          String(url).includes("/media/media-created-1/complete") &&
          init?.method === "POST"
      )
    ).toBe(true)
    expect(await screen.findByText("clip.mp4")).toBeInTheDocument()
  })

  it("deletes media from the card actions", async () => {
    const { fetchMock } = stubApi([launch])
    const user = userEvent.setup()

    renderMediaPage()

    await screen.findByText("launch.png")
    await user.click(
      screen.getByRole("button", { name: "Actions for launch.png" })
    )
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }))

    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete media?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete media" })
    )

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(
          ([url, init]) =>
            String(url).includes("/media/media-1?") && init?.method === "DELETE"
        )
      ).toBe(true)
    })
    expect(await screen.findByText("No media yet")).toBeInTheDocument()
  })

  it("opens the upload dialog and fills metadata from the selected file", async () => {
    stubApi([launch])
    const user = userEvent.setup()

    renderMediaPage()

    await screen.findByText("launch.png")
    await user.click(screen.getByRole("button", { name: /Upload media/i }))

    const dialog = await screen.findByRole("dialog")
    expect(
      within(dialog).getByRole("heading", { name: "Upload media" })
    ).toBeInTheDocument()

    const file = new File(["hello"], "clip.mp4", { type: "video/mp4" })
    await user.upload(within(dialog).getByLabelText("File"), file)

    expect(within(dialog).getByDisplayValue("clip.mp4")).toBeInTheDocument()
    expect(within(dialog).getAllByText("mp4").length).toBeGreaterThan(0)
  })
})
