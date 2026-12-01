import { requestJSON } from "@/lib/api-client"
import type {
  CreateMediaInput,
  Media,
  MediaPage,
  MediaUploadResult,
  StartMediaUploadInput,
  UpdateMediaInput,
} from "@/features/media/types"

export const MEDIA_PAGE_SIZE = 20

function mediaQuery(orgId: string, tags: string[]): URLSearchParams {
  const query = new URLSearchParams({ orgId })
  if (tags.length > 0) {
    query.set("tags", tags.join(","))
  }
  return query
}

export function listMedia(
  orgId: string,
  tags: string[],
  offset = 0,
  limit = MEDIA_PAGE_SIZE
): Promise<MediaPage> {
  const query = mediaQuery(orgId, tags)
  query.set("limit", String(limit))
  query.set("offset", String(offset))
  return requestJSON<MediaPage>(
    `/orgs/${encodeURIComponent(orgId)}/media?${query}`,
    {
      method: "GET",
    }
  )
}

export function createMedia(
  orgId: string,
  input: CreateMediaInput
): Promise<MediaUploadResult> {
  const query = new URLSearchParams({ orgId })
  return requestJSON<MediaUploadResult>(
    `/orgs/${encodeURIComponent(orgId)}/media?${query}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }
  )
}

export function startMediaUpload(
  orgId: string,
  mediaId: string,
  input: StartMediaUploadInput
): Promise<MediaUploadResult> {
  const query = new URLSearchParams({ orgId })
  return requestJSON<MediaUploadResult>(
    `/orgs/${encodeURIComponent(orgId)}/media/${encodeURIComponent(mediaId)}/upload?${query}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }
  )
}

export function completeMedia(orgId: string, mediaId: string): Promise<Media> {
  const query = new URLSearchParams({ orgId })
  return requestJSON<Media>(
    `/orgs/${encodeURIComponent(orgId)}/media/${encodeURIComponent(mediaId)}/complete?${query}`,
    { method: "POST" }
  )
}

export function updateMedia(
  orgId: string,
  mediaId: string,
  input: UpdateMediaInput
): Promise<Media> {
  const query = new URLSearchParams({ orgId })
  return requestJSON<Media>(
    `/orgs/${encodeURIComponent(orgId)}/media/${encodeURIComponent(mediaId)}?${query}`,
    {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }
  )
}

export async function deleteMedia(
  orgId: string,
  mediaId: string
): Promise<void> {
  const query = new URLSearchParams({ orgId })
  await requestJSON<void>(
    `/orgs/${encodeURIComponent(orgId)}/media/${encodeURIComponent(mediaId)}?${query}`,
    { method: "DELETE" }
  )
}
