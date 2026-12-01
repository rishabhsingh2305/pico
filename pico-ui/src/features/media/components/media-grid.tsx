import { MediaCard } from "@/features/media/components/media-card"
import type { Media } from "@/features/media/types"

type MediaGridProps = {
  items: Media[]
  activeTags: string[]
  canWrite: boolean
  canDelete: boolean
  busyId: string | null
  onToggleTag: (tag: string) => void
  onPreview: (media: Media) => void
  onEdit: (media: Media) => void
  onReplace: (media: Media) => void
  onRetry: (media: Media) => void
  onDelete: (media: Media) => void
}

export function MediaGrid({
  items,
  activeTags,
  canWrite,
  canDelete,
  busyId,
  onToggleTag,
  onPreview,
  onEdit,
  onReplace,
  onRetry,
  onDelete,
}: MediaGridProps) {
  return (
    <ul className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
      {items.map((media) => (
        <li key={media.id}>
          <MediaCard
            media={media}
            activeTags={activeTags}
            canWrite={canWrite}
            canDelete={canDelete}
            busy={busyId === media.id}
            onToggleTag={onToggleTag}
            onPreview={onPreview}
            onEdit={onEdit}
            onReplace={onReplace}
            onRetry={onRetry}
            onDelete={onDelete}
          />
        </li>
      ))}
    </ul>
  )
}
