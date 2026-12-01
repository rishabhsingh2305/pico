import { useId, useState, type FormEvent } from "react"
import { CircleAlertIcon } from "lucide-react"

import { TagInput } from "@/components/tag-input"
import { Badge } from "@/components/ui/badge"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
} from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { isSessionInvalidError } from "@/features/auth/session"
import { updateMedia } from "@/features/media/api"
import { mediaErrorMessage } from "@/features/media/error-message"
import type { Media } from "@/features/media/types"
import {
  expiryISO,
  extensionForMedia,
  normalizeMediaTags,
  toDateTimeLocal,
  validateMediaMetadata,
  type MediaMetadataErrors,
} from "@/features/media/validation"

type EditMediaDialogProps = {
  orgId: string
  media: Media
  onUpdated: (media: Media) => void
  onCancel: () => void
  onSessionInvalid: () => void
}

export function EditMediaDialog({
  orgId,
  media,
  onUpdated,
  onCancel,
  onSessionInvalid,
}: EditMediaDialogProps) {
  const id = useId()
  const nameId = `${id}-name`
  const tagsId = `${id}-tags`
  const expiryId = `${id}-expiry`
  const extension = extensionForMedia(media)

  const [name, setName] = useState(media.name)
  const [tags, setTags] = useState<string[]>(media.tags)
  const [temporary, setTemporary] = useState(media.expiresAt !== null)
  const [expiresAtLocal, setExpiresAtLocal] = useState(
    toDateTimeLocal(media.expiresAt)
  )
  const [errors, setErrors] = useState<MediaMetadataErrors>({})
  const [formError, setFormError] = useState("")
  const [isSubmitting, setIsSubmitting] = useState(false)

  function clearError(field: keyof MediaMetadataErrors) {
    if (errors[field]) {
      setErrors((current) => ({ ...current, [field]: undefined }))
    }
    if (formError) {
      setFormError("")
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (isSubmitting) {
      return
    }

    const nextTags = normalizeMediaTags(tags, extension)
    const nextErrors = validateMediaMetadata({
      name,
      tags: nextTags,
      temporary,
      expiresAtLocal,
    })
    setErrors(nextErrors)
    setFormError("")
    if (Object.keys(nextErrors).length > 0) {
      return
    }

    setIsSubmitting(true)
    try {
      const updated = await updateMedia(orgId, media.id, {
        name: name.trim(),
        tags: nextTags,
        expiresAt: expiryISO(temporary, expiresAtLocal),
      })
      setIsSubmitting(false)
      onUpdated(updated)
    } catch (error) {
      if (isSessionInvalidError(error)) {
        onSessionInvalid()
        return
      }
      setFormError(mediaErrorMessage(error))
      setIsSubmitting(false)
    }
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !isSubmitting) {
          onCancel()
        }
      }}
    >
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="font-display text-2xl tracking-tight">
            Edit media
          </DialogTitle>
          <DialogDescription>
            Update the display name, tags, or expiry for “{media.name}”.
          </DialogDescription>
        </DialogHeader>

        <form
          onSubmit={handleSubmit}
          noValidate
          aria-busy={isSubmitting}
          className="flex flex-col gap-4"
        >
          <Field data-invalid={Boolean(errors.name)}>
            <FieldLabel htmlFor={nameId}>Name</FieldLabel>
            <Input
              id={nameId}
              name="name"
              value={name}
              onChange={(event) => {
                setName(event.target.value)
                clearError("name")
              }}
              disabled={isSubmitting}
              aria-invalid={Boolean(errors.name)}
            />
            <FieldError>{errors.name}</FieldError>
          </Field>

          <Field data-invalid={Boolean(errors.tags)}>
            <FieldLabel htmlFor={tagsId}>
              Tags
              <Badge variant="outline" className="font-mono text-[10px]">
                {extension}
              </Badge>
            </FieldLabel>
            <TagInput
              id={tagsId}
              name="tags"
              value={tags}
              onChange={(nextTags) => {
                setTags(nextTags)
                clearError("tags")
              }}
              placeholder="video, marketing"
              disabled={isSubmitting}
              invalid={Boolean(errors.tags)}
            />
            <FieldDescription>
              The extension tag is included automatically on save. Up to 20
              tags.
            </FieldDescription>
            <FieldError>{errors.tags}</FieldError>
          </Field>

          <Field orientation="horizontal">
            <div className="flex flex-1 flex-col gap-0.5">
              <FieldLabel htmlFor={expiryId}>Temporary file</FieldLabel>
              <FieldDescription>
                Permanent files stay until deleted.
              </FieldDescription>
            </div>
            <Switch
              id={expiryId}
              checked={temporary}
              onCheckedChange={(checked) => {
                setTemporary(checked)
                clearError("expiresAt")
              }}
              disabled={isSubmitting}
            />
          </Field>

          {temporary ? (
            <Field data-invalid={Boolean(errors.expiresAt)}>
              <FieldLabel htmlFor={`${expiryId}-value`}>Expiry</FieldLabel>
              <Input
                id={`${expiryId}-value`}
                name="expiresAt"
                type="datetime-local"
                value={expiresAtLocal}
                min={toDateTimeLocal(new Date().toISOString())}
                onChange={(event) => {
                  setExpiresAtLocal(event.target.value)
                  clearError("expiresAt")
                }}
                disabled={isSubmitting}
                aria-invalid={Boolean(errors.expiresAt)}
              />
              <FieldError>{errors.expiresAt}</FieldError>
            </Field>
          ) : null}

          {formError ? (
            <Alert variant="destructive">
              <CircleAlertIcon aria-hidden="true" />
              <AlertDescription>{formError}</AlertDescription>
            </Alert>
          ) : null}

          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button
              type="button"
              variant="outline"
              onClick={onCancel}
              disabled={isSubmitting}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={isSubmitting}
              className="w-full sm:w-auto"
            >
              {isSubmitting ? (
                <>
                  <Spinner data-icon="inline-start" />
                  Saving...
                </>
              ) : (
                "Save changes"
              )}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
