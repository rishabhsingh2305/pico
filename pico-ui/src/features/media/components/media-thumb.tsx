import { useState } from "react"
import {
  CloudUploadIcon,
  FileCodeIcon,
  FileIcon,
  FileTextIcon,
  FilmIcon,
  ImageIcon,
  MusicIcon,
  PlayIcon,
} from "lucide-react"

import { mediaKind } from "@/features/media/format"
import type { Media } from "@/features/media/types"
import { extensionForMedia } from "@/features/media/validation"

type MediaThumbProps = {
  media: Media
}

export function MediaThumb({ media }: MediaThumbProps) {
  const [imageFailed, setImageFailed] = useState(false)
  const [videoFailed, setVideoFailed] = useState(false)
  const kind = mediaKind(media.contentType)
  const extension = extensionForMedia(media)

  if (media.status === "pending" || media.url === "") {
    return (
      <div className="flex h-full w-full flex-col items-center justify-center gap-2 bg-muted/60 text-muted-foreground">
        <CloudUploadIcon className="size-8" aria-hidden="true" />
        <span className="text-[10px] font-medium tracking-[0.14em] uppercase">
          Upload pending
        </span>
      </div>
    )
  }

  if (kind === "image" && !imageFailed) {
    return (
      <img
        src={media.url}
        alt=""
        loading="lazy"
        decoding="async"
        onError={() => setImageFailed(true)}
        className="h-full w-full object-cover transition-transform duration-300 group-hover/card:scale-[1.02]"
      />
    )
  }

  if (kind === "video" && !videoFailed) {
    return (
      <div className="relative h-full w-full bg-black">
        <video
          src={media.url}
          preload="metadata"
          muted
          playsInline
          aria-hidden="true"
          onError={() => setVideoFailed(true)}
          className="h-full w-full object-cover"
        />
        <span className="pointer-events-none absolute inset-0 flex items-center justify-center">
          <span className="flex size-11 items-center justify-center rounded-full bg-background/85 text-foreground shadow-sm">
            <PlayIcon className="size-5 pl-0.5" aria-hidden="true" />
          </span>
        </span>
      </div>
    )
  }

  const Icon =
    kind === "video"
      ? FilmIcon
      : kind === "audio"
        ? MusicIcon
        : kind === "html" || kind === "code"
          ? FileCodeIcon
          : kind === "pdf"
            ? FileTextIcon
            : kind === "image"
              ? ImageIcon
              : FileIcon

  return (
    <div className="flex h-full w-full flex-col items-center justify-center gap-3 bg-muted text-muted-foreground">
      <Icon className="size-9" aria-hidden="true" />
      <span className="rounded-full border border-border/80 bg-background/70 px-2 py-0.5 font-mono text-[10px] font-semibold tracking-[0.16em] uppercase">
        {extension}
      </span>
    </div>
  )
}
