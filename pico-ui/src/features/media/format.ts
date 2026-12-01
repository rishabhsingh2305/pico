import { format, parseISO } from "date-fns"

import type { Media, MediaKind } from "@/features/media/types"

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return "0 B"
  }
  if (bytes < 1024) {
    return `${Math.round(bytes)} B`
  }

  const units = ["KB", "MB", "GB", "TB"]
  let value = bytes / 1024
  let unit = units[0]
  for (let index = 1; index < units.length && value >= 1024; index += 1) {
    value /= 1024
    unit = units[index]
  }
  const precision = value >= 100 ? 0 : value >= 10 ? 1 : 2
  return `${value.toFixed(precision)} ${unit}`
}

export function formatMediaDate(iso: string): string {
  const date = parseISO(iso)
  if (Number.isNaN(date.getTime())) {
    return iso
  }
  return format(date, "MMM d, yyyy HH:mm")
}

export function formatMediaExpiry(
  media: Pick<Media, "permanent" | "expiresAt">
): string {
  if (media.permanent || media.expiresAt === null) {
    return "Permanent"
  }
  return `Expires ${formatMediaDate(media.expiresAt)}`
}

export function mediaKind(contentType: string): MediaKind {
  const type = contentType.toLowerCase().split(";")[0]?.trim() ?? ""
  if (type.startsWith("image/")) {
    return "image"
  }
  if (type.startsWith("video/")) {
    return "video"
  }
  if (type.startsWith("audio/")) {
    return "audio"
  }
  if (type === "text/html" || type === "application/xhtml+xml") {
    return "html"
  }
  if (type === "application/pdf") {
    return "pdf"
  }
  if (
    type.includes("javascript") ||
    type.includes("ecmascript") ||
    type === "application/json" ||
    type === "text/css" ||
    type.includes("xml")
  ) {
    return "code"
  }
  return "file"
}
