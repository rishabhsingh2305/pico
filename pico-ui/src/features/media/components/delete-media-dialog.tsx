import { Trash2Icon } from "lucide-react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogMedia,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Spinner } from "@/components/ui/spinner"
import type { Media } from "@/features/media/types"

type DeleteMediaDialogProps = {
  media: Media | null
  deleting: boolean
  onCancel: () => void
  onConfirm: () => void
}

export function DeleteMediaDialog({
  media,
  deleting,
  onCancel,
  onConfirm,
}: DeleteMediaDialogProps) {
  return (
    <AlertDialog
      open={media !== null}
      onOpenChange={(open) => {
        if (!open && !deleting) {
          onCancel()
        }
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogMedia>
            <Trash2Icon aria-hidden="true" />
          </AlertDialogMedia>
          <AlertDialogTitle>Delete media?</AlertDialogTitle>
          <AlertDialogDescription>
            This permanently deletes every stored version of{" "}
            <span className="font-medium text-foreground">{media?.name}</span>.
            Its public URL stops working and cannot be restored.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={deleting}>Cancel</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={deleting}
            onClick={onConfirm}
          >
            {deleting ? (
              <>
                <Spinner data-icon="inline-start" />
                Deleting...
              </>
            ) : (
              "Delete media"
            )}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
