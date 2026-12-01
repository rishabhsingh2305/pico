import {
  ExternalLinkIcon,
  FileCodeIcon,
  FileIcon,
  FileTextIcon,
  FilmIcon,
  MusicIcon,
} from "lucide-react"

import { CopyButton } from "@/components/copy-button"
import { Badge } from "@/components/ui/badge"
import { buttonVariants } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  formatBytes,
  formatMediaDate,
  mediaKind,
} from "@/features/media/format"
import type { Media } from "@/features/media/types"

type MediaPreviewDialogProps = {
  media: Media | null
  onClose: () => void
}

export function MediaPreviewDialog({
  media,
  onClose,
}: MediaPreviewDialogProps) {
  if (!media) {
    return null
  }

  const kind = mediaKind(media.contentType)
  const Icon =
    kind === "video"
      ? FilmIcon
      : kind === "audio"
        ? MusicIcon
        : kind === "html" || kind === "code"
          ? FileCodeIcon
          : kind === "pdf"
            ? FileTextIcon
            : FileIcon

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          onClose()
        }
      }}
    >
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle className="truncate font-display text-2xl tracking-tight">
            {media.name}
          </DialogTitle>
          <DialogDescription>
            {media.contentType} · {formatBytes(media.size)} · Updated{" "}
            {formatMediaDate(media.updatedAt)}
          </DialogDescription>
        </DialogHeader>

        <div className="flex min-h-48 items-center justify-center overflow-hidden rounded-lg bg-muted/50 ring-1 ring-foreground/10">
          {kind === "image" ? (
            <img
              src={media.url}
              alt={media.name}
              className="max-h-[65svh] w-full object-contain"
            />
          ) : kind === "video" ? (
            <video
              src={media.url}
              controls
              playsInline
              className="max-h-[65svh] w-full bg-black"
            />
          ) : kind === "audio" ? (
            <audio src={media.url} controls className="w-full px-4" />
          ) : (
            <div className="flex flex-col items-center gap-3 px-6 py-12 text-center text-muted-foreground">
              <Icon className="size-12" aria-hidden="true" />
              <div>
                <p className="font-medium text-foreground">
                  Preview is not available inline.
                </p>
                <p className="mt-1 max-w-sm text-sm">
                  Open this file in a new tab. Uploaded HTML and scripts run on
                  the media origin, not inside Pico.
                </p>
              </div>
            </div>
          )}
        </div>

        <div className="flex flex-wrap gap-1">
          {media.tags.map((tag) => (
            <Badge key={tag} variant="outline">
              {tag}
            </Badge>
          ))}
        </div>

        <DialogFooter>
          <CopyButton value={media.url} label={`Copy URL for ${media.name}`} />
          <a
            href={media.url}
            target="_blank"
            rel="noreferrer"
            className={buttonVariants({ variant: "outline" })}
          >
            <ExternalLinkIcon data-icon="inline-start" aria-hidden="true" />
            Open in new tab
          </a>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
