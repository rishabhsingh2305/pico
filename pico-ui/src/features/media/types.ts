export type MediaStatus = "pending" | "ready" | "deleting"

export type Media = {
  id: string
  orgId: string
  userId: string
  name: string
  contentType: string
  size: number
  status: MediaStatus
  expiresAt: string | null
  permanent: boolean
  tags: string[]
  url: string
  createdAt: string
  updatedAt: string
}

export type MediaPage = {
  items: Media[]
  nextOffset: number | null
}

export type MediaUploadTarget = {
  url: string
  method: "PUT"
  headers: Record<string, string>
  expiresAt: string
}

export type MediaUploadResult = {
  media: Media
  upload: MediaUploadTarget
}

export type CreateMediaInput = {
  name: string
  contentType: string
  size: number
  tags: string[]
  expiresAt?: string | null
}

export type StartMediaUploadInput = {
  contentType: string
  size: number
}

export type UpdateMediaInput = {
  name?: string
  tags?: string[]
  expiresAt?: string | null
}

export type MediaKind =
  "image" | "video" | "audio" | "html" | "pdf" | "code" | "file"
