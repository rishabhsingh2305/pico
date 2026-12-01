import { byteLength } from "@/lib/text"
import type { Media } from "@/features/media/types"

export const MAX_MEDIA_BYTES = 1024 * 1024 * 1024
const MAX_MEDIA_NAME_BYTES = 120
const MAX_TAGS = 20
const MAX_TAG_BYTES = 32
const MAX_EXTENSION_LENGTH = 16

export type UploadFormErrors = {
  file?: string
  name?: string
  tags?: string
  expiresAt?: string
}

export type MediaMetadataErrors = {
  name?: string
  tags?: string
  expiresAt?: string
}

export type UploadFormValues = {
  file: File | null
  name: string
  tags: string[]
  temporary: boolean
  expiresAtLocal: string
}

export type MediaMetadataValues = {
  name: string
  tags: string[]
  temporary: boolean
  expiresAtLocal: string
}

export function extensionFromName(name: string): string | undefined {
  const base = name.trim().split(/[\\/]/).pop() ?? ""
  const index = base.lastIndexOf(".")
  if (index <= 0 || index === base.length - 1) {
    return undefined
  }
  return sanitizeExtension(base.slice(index + 1))
}

export function extensionFromContentType(
  contentType: string
): string | undefined {
  const subtype = contentType.toLowerCase().split(";")[0]?.split("/")[1]?.trim()
  if (!subtype) {
    return undefined
  }

  const special: Record<string, string | undefined> = {
    "svg+xml": "svg",
    "xhtml+xml": "html",
    javascript: "js",
    "x-javascript": "js",
    ecmascript: "js",
    "x-ecmascript": "js",
    plain: "txt",
    "octet-stream": undefined,
  }
  if (subtype in special) {
    return special[subtype]
  }
  if (subtype.startsWith("vnd.")) {
    return undefined
  }

  return sanitizeExtension(subtype.split("+")[0] ?? subtype)
}

export function extensionForFile(file: File): string {
  return (
    extensionFromName(file.name) ?? extensionFromContentType(file.type) ?? "bin"
  )
}

export function extensionForMedia(
  media: Pick<Media, "name" | "contentType">
): string {
  return (
    extensionFromName(media.name) ??
    extensionFromContentType(media.contentType) ??
    "bin"
  )
}

export function sanitizeExtension(raw: string): string | undefined {
  const extension = raw.trim().replace(/^\./, "").toLowerCase()
  if (extension === "" || extension.length > MAX_EXTENSION_LENGTH) {
    return undefined
  }
  if (!/^[a-z0-9]+$/.test(extension)) {
    return undefined
  }
  return extension
}

export function normalizeMediaTags(
  tags: string[],
  extension: string
): string[] {
  const seen = new Set<string>()
  const normalized: string[] = []

  for (const rawTag of [extension, ...tags]) {
    const tag = rawTag.trim().toLowerCase()
    if (tag === "" || seen.has(tag)) {
      continue
    }
    seen.add(tag)
    normalized.push(tag)
  }

  return normalized
}

export function validateMediaTags(tags: string[]): string | undefined {
  const normalized = normalizeMediaTags(tags, tags[0] ?? "")
  if (normalized.length === 0) {
    return "Add at least one tag, including the file extension."
  }
  if (normalized.length > MAX_TAGS) {
    return "Use at most 20 tags."
  }
  if (normalized.some((tag) => byteLength(tag) > MAX_TAG_BYTES)) {
    return "Each tag must be at most 32 characters."
  }
  return undefined
}

export function validateUploadForm(values: UploadFormValues): UploadFormErrors {
  const errors: UploadFormErrors = {}
  const file = values.file

  if (!file) {
    errors.file = "Choose a file to upload."
  } else if (file.size <= 0) {
    errors.file = "Choose a non-empty file."
  } else if (file.size > MAX_MEDIA_BYTES) {
    errors.file = "Media files must be 1 GiB or smaller."
  }

  const nameError = validateName(values.name)
  if (nameError) {
    errors.name = nameError
  }

  const tagsError = validateMediaTags(
    normalizeMediaTags(values.tags, file ? extensionForFile(file) : "bin")
  )
  if (tagsError) {
    errors.tags = tagsError
  }

  const expiryError = validateExpiry(values.temporary, values.expiresAtLocal)
  if (expiryError) {
    errors.expiresAt = expiryError
  }

  return errors
}

export function validateMediaMetadata(
  values: MediaMetadataValues
): MediaMetadataErrors {
  const errors: MediaMetadataErrors = {}
  const nameError = validateName(values.name)
  if (nameError) {
    errors.name = nameError
  }
  const tagsError = validateMediaTags(values.tags)
  if (tagsError) {
    errors.tags = tagsError
  }
  const expiryError = validateExpiry(values.temporary, values.expiresAtLocal)
  if (expiryError) {
    errors.expiresAt = expiryError
  }
  return errors
}

export function validateExpiry(
  temporary: boolean,
  expiresAtLocal: string
): string | undefined {
  if (!temporary) {
    return undefined
  }
  if (expiresAtLocal.trim() === "") {
    return "Choose an expiry date and time."
  }
  const expiry = new Date(expiresAtLocal)
  if (Number.isNaN(expiry.getTime())) {
    return "Choose a valid expiry date and time."
  }
  if (expiry.getTime() <= Date.now()) {
    return "Expiry must be in the future."
  }
  return undefined
}

export function expiryISO(
  temporary: boolean,
  expiresAtLocal: string
): string | null {
  if (!temporary) {
    return null
  }
  return new Date(expiresAtLocal).toISOString()
}

export function toDateTimeLocal(iso: string | null): string {
  if (!iso) {
    return ""
  }
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ""
  }
  const pad = (value: number) => String(value).padStart(2, "0")
  return [
    `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`,
    `${pad(date.getHours())}:${pad(date.getMinutes())}`,
  ].join("T")
}

function validateName(raw: string): string | undefined {
  const name = raw.trim()
  if (name === "") {
    return "Enter a name."
  }
  if (byteLength(name) > MAX_MEDIA_NAME_BYTES) {
    return "Name must be at most 120 characters."
  }
  return undefined
}
