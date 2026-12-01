import {
  ExternalLinkIcon,
  EyeIcon,
  MoreHorizontalIcon,
  PencilIcon,
  RefreshCwIcon,
  ReplaceIcon,
  Trash2Icon,
} from "lucide-react"

import { CopyButton } from "@/components/copy-button"
import { Badge } from "@/components/ui/badge"
import { buttonVariants } from "@/components/ui/button"
import { Card, CardContent, CardFooter } from "@/components/ui/card"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { MediaThumb } from "@/features/media/components/media-thumb"
import { formatBytes, formatMediaExpiry } from "@/features/media/format"
import type { Media } from "@/features/media/types"
import { extensionForMedia } from "@/features/media/validation"

type MediaCardProps = {
  media: Media
  activeTags: string[]
  canWrite: boolean
  canDelete: boolean
  busy: boolean
  onToggleTag: (tag: string) => void
  onPreview: (media: Media) => void
  onEdit: (media: Media) => void
  onReplace: (media: Media) => void
  onRetry: (media: Media) => void
  onDelete: (media: Media) => void
}

export function MediaCard({
  media,
  activeTags,
  canWrite,
  canDelete,
  busy,
  onToggleTag,
  onPreview,
  onEdit,
  onReplace,
  onRetry,
  onDelete,
}: MediaCardProps) {
  const ready = media.status === "ready" && media.url !== ""
  const extension = extensionForMedia(media)
  const visibleTags = media.tags.slice(0, 4)
  const hiddenTags = Math.max(0, media.tags.length - visibleTags.length)

  return (
    <Card className="group/card gap-0 pt-0">
      <button
        type="button"
        onClick={() => ready && onPreview(media)}
        disabled={!ready}
        aria-label={
          ready ? `Preview ${media.name}` : `${media.name} is pending`
        }
        className="relative block aspect-[4/3] w-full overflow-hidden bg-muted text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-default"
      >
        <MediaThumb media={media} />
        <div className="absolute top-2 left-2 flex flex-wrap gap-1">
          <Badge variant="secondary" className="bg-background/85 backdrop-blur">
            {extension}
          </Badge>
          {media.status === "pending" ? (
            <Badge variant="outline" className="bg-background/85 backdrop-blur">
              Pending
            </Badge>
          ) : null}
        </div>
        {ready ? (
          <span className="pointer-events-none absolute inset-0 flex items-center justify-center bg-foreground/0 text-background opacity-0 transition-all duration-200 group-hover/card:bg-foreground/20 group-hover/card:opacity-100">
            <span className="flex items-center gap-1.5 rounded-full bg-background/90 px-3 py-1.5 text-xs font-medium text-foreground shadow-sm">
              <EyeIcon className="size-3.5" aria-hidden="true" />
              Preview
            </span>
          </span>
        ) : null}
      </button>

      <CardContent className="flex flex-col gap-3 pt-4">
        <div className="min-w-0">
          <p
            title={media.name}
            className="truncate font-heading text-base leading-snug font-medium"
          >
            {media.name}
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            {formatBytes(media.size)} · {formatMediaExpiry(media)}
          </p>
        </div>

        {media.tags.length > 0 ? (
          <div className="flex flex-wrap items-center gap-1">
            {visibleTags.map((tag) => {
              const active = activeTags.includes(tag)
              return (
                <button
                  key={tag}
                  type="button"
                  onClick={() => onToggleTag(tag)}
                  aria-pressed={active}
                  className="rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
                >
                  <Badge
                    variant={
                      tag === extension
                        ? "outline"
                        : active
                          ? "default"
                          : "secondary"
                    }
                    className="cursor-pointer"
                  >
                    {tag}
                  </Badge>
                </button>
              )
            })}
            {hiddenTags > 0 ? (
              <Badge variant="secondary">+{hiddenTags}</Badge>
            ) : null}
          </div>
        ) : null}
      </CardContent>

      <CardFooter className="mt-4 justify-between gap-2">
        <span className="truncate text-xs text-muted-foreground">
          {ready ? "Public URL ready" : "Waiting for upload"}
        </span>
        <div className="flex shrink-0 items-center gap-1">
          {ready ? (
            <CopyButton
              value={media.url}
              label={`Copy URL for ${media.name}`}
            />
          ) : null}
          <MediaActions
            media={media}
            ready={ready}
            canWrite={canWrite}
            canDelete={canDelete}
            busy={busy}
            onPreview={onPreview}
            onEdit={onEdit}
            onReplace={onReplace}
            onRetry={onRetry}
            onDelete={onDelete}
          />
        </div>
      </CardFooter>
    </Card>
  )
}

type MediaActionsProps = {
  media: Media
  ready: boolean
  canWrite: boolean
  canDelete: boolean
  busy: boolean
  onPreview: (media: Media) => void
  onEdit: (media: Media) => void
  onReplace: (media: Media) => void
  onRetry: (media: Media) => void
  onDelete: (media: Media) => void
}

function MediaActions({
  media,
  ready,
  canWrite,
  canDelete,
  busy,
  onPreview,
  onEdit,
  onReplace,
  onRetry,
  onDelete,
}: MediaActionsProps) {
  if (!ready && !canWrite && !canDelete) {
    return null
  }
  if (ready && !canWrite && !canDelete) {
    return null
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
        aria-label={`Actions for ${media.name}`}
      >
        <MoreHorizontalIcon aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        {ready ? (
          <>
            <DropdownMenuItem onClick={() => onPreview(media)}>
              <EyeIcon aria-hidden="true" />
              Preview
            </DropdownMenuItem>
            <DropdownMenuItem
              onClick={() =>
                window.open(media.url, "_blank", "noopener,noreferrer")
              }
            >
              <ExternalLinkIcon aria-hidden="true" />
              Open in new tab
            </DropdownMenuItem>
          </>
        ) : null}
        {canWrite ? (
          <>
            <DropdownMenuSeparator />
            {ready ? (
              <DropdownMenuItem onClick={() => onReplace(media)}>
                <ReplaceIcon aria-hidden="true" />
                Replace file
              </DropdownMenuItem>
            ) : (
              <DropdownMenuItem onClick={() => onRetry(media)}>
                <RefreshCwIcon aria-hidden="true" />
                Retry upload
              </DropdownMenuItem>
            )}
            <DropdownMenuItem onClick={() => onEdit(media)}>
              <PencilIcon aria-hidden="true" />
              Edit details
            </DropdownMenuItem>
          </>
        ) : null}
        {canDelete ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              variant="destructive"
              disabled={busy}
              onClick={() => onDelete(media)}
            >
              <Trash2Icon aria-hidden="true" />
              Delete
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
