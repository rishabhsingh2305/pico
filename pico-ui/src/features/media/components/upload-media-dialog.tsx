import { useId, useRef, useState, type FormEvent } from "react"
import { CircleAlertIcon, UploadIcon } from "lucide-react"

import { TagInput } from "@/components/tag-input"
import { Alert, AlertDescription } from "@/components/ui/alert"
import {
  Attachment,
  AttachmentContent,
  AttachmentDescription,
  AttachmentMedia,
  AttachmentTitle,
} from "@/components/ui/attachment"
import { Badge } from "@/components/ui/badge"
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
import {
  Progress,
  ProgressLabel,
  ProgressValue,
} from "@/components/ui/progress"
import { Spinner } from "@/components/ui/spinner"
import { Switch } from "@/components/ui/switch"
import { isSessionInvalidError } from "@/features/auth/session"
import {
  completeMedia,
  createMedia,
  deleteMedia,
  startMediaUpload,
  updateMedia,
} from "@/features/media/api"
import { mediaErrorMessage } from "@/features/media/error-message"
import { formatBytes } from "@/features/media/format"
import type {
  Media,
  MediaUploadResult,
  MediaUploadTarget,
} from "@/features/media/types"
import { uploadFileToStorage } from "@/features/media/upload"
import {
  MAX_MEDIA_BYTES,
  expiryISO,
  extensionForFile,
  extensionForMedia,
  normalizeMediaTags,
  toDateTimeLocal,
  validateMediaTags,
  validateUploadForm,
  type UploadFormErrors,
} from "@/features/media/validation"

export type MediaUploadMode = "create" | "replace" | "retry"

type UploadSession = {
  media: Media
  upload: MediaUploadTarget
  file: File
  contentType: string
  size: number
}

type UploadPhase = "idle" | "creating" | "uploading" | "completing" | "done"

type UploadMediaDialogProps = {
  orgId: string
  mode: MediaUploadMode
  media?: Media
  onClose: () => void
  onUploaded: (media: Media) => void
  onSessionInvalid: () => void
}

function sameTags(left: string[], right: string[]): boolean {
  if (left.length !== right.length) {
    return false
  }
  const sortedLeft = [...left].sort()
  const sortedRight = [...right].sort()
  return sortedLeft.every((tag, index) => tag === sortedRight[index])
}

export function UploadMediaDialog({
  orgId,
  mode,
  media,
  onClose,
  onUploaded,
  onSessionInvalid,
}: UploadMediaDialogProps) {
  const id = useId()
  const fileId = `${id}-file`
  const nameId = `${id}-name`
  const tagsId = `${id}-tags`
  const temporaryId = `${id}-temporary`
  const expiryId = `${id}-expiry`

  const [file, setFile] = useState<File | null>(null)
  const [name, setName] = useState(mode === "create" ? "" : (media?.name ?? ""))
  const [tags, setTags] = useState<string[]>(
    mode === "create" ? [] : (media?.tags ?? [])
  )
  const [temporary, setTemporary] = useState(
    mode === "create" ? false : Boolean(media?.expiresAt)
  )
  const [expiresAtLocal, setExpiresAtLocal] = useState(
    mode === "create" ? "" : toDateTimeLocal(media?.expiresAt ?? null)
  )
  const [nameTouched, setNameTouched] = useState(false)
  const [errors, setErrors] = useState<UploadFormErrors>({})
  const [formError, setFormError] = useState("")
  const [phase, setPhase] = useState<UploadPhase>("idle")
  const [progress, setProgress] = useState(0)
  const [session, setSession] = useState<UploadSession | null>(null)
  const [completed, setCompleted] = useState<Media | null>(null)
  const abortRef = useRef<AbortController | null>(null)

  const busy =
    phase === "creating" || phase === "uploading" || phase === "completing"
  const extension = file
    ? extensionForFile(file)
    : media
      ? extensionForMedia(media)
      : ""
  const finalTags =
    extension === "" ? tags : normalizeMediaTags(tags, extension)

  function clearError(field: keyof UploadFormErrors) {
    if (errors[field]) {
      setErrors((current) => ({ ...current, [field]: undefined }))
    }
    if (formError) {
      setFormError("")
    }
  }

  function handleFile(nextFile: File | undefined) {
    if (!nextFile) {
      return
    }
    if (nextFile.size <= 0) {
      setErrors((current) => ({ ...current, file: "Choose a non-empty file." }))
      return
    }
    if (nextFile.size > MAX_MEDIA_BYTES) {
      setErrors((current) => ({
        ...current,
        file: "Media files must be 1 GiB or smaller.",
      }))
      return
    }

    const previousExtension = file
      ? extensionForFile(file)
      : media
        ? extensionForMedia(media)
        : undefined
    const nextExtension = extensionForFile(nextFile)

    setFile(nextFile)
    setErrors((current) => ({ ...current, file: undefined }))
    setFormError("")
    if (mode === "create" && !nameTouched) {
      setName(nextFile.name)
    }
    setTags((current) => {
      const next = current.filter((tag) => tag !== previousExtension)
      if (!next.includes(nextExtension)) {
        next.push(nextExtension)
      }
      return next
    })
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || completed) {
      return
    }

    const selectedFile = session?.file ?? file
    if (!selectedFile) {
      setErrors((current) => ({ ...current, file: "Choose a file to upload." }))
      return
    }

    const contentType = selectedFile.type || "application/octet-stream"
    const nextTags = normalizeMediaTags(tags, extensionForFile(selectedFile))
    const tagError = validateMediaTags(nextTags)
    const nextErrors =
      mode === "create"
        ? validateUploadForm({
            file: selectedFile,
            name,
            tags: nextTags,
            temporary,
            expiresAtLocal,
          })
        : {
            ...(selectedFile.size > MAX_MEDIA_BYTES
              ? { file: "Media files must be 1 GiB or smaller." }
              : {}),
            ...(tagError ? { tags: tagError } : {}),
          }

    setErrors(nextErrors)
    setFormError("")
    if (Object.keys(nextErrors).length > 0) {
      return
    }

    let active = session
    try {
      if (!active) {
        setPhase("creating")
        const result: MediaUploadResult =
          mode === "create"
            ? await createMedia(orgId, {
                name: name.trim(),
                contentType,
                size: selectedFile.size,
                tags: nextTags,
                expiresAt: expiryISO(temporary, expiresAtLocal),
              })
            : await startMediaUpload(orgId, media?.id ?? "", {
                contentType,
                size: selectedFile.size,
              })
        active = {
          media: result.media,
          upload: result.upload,
          file: selectedFile,
          contentType,
          size: selectedFile.size,
        }
        setSession(active)
      } else if (Date.now() >= new Date(active.upload.expiresAt).getTime()) {
        setPhase("creating")
        const refreshed = await startMediaUpload(orgId, active.media.id, {
          contentType,
          size: selectedFile.size,
        })
        active = {
          ...active,
          media: refreshed.media,
          upload: refreshed.upload,
        }
        setSession(active)
      }

      setPhase("uploading")
      setProgress(0)
      const controller = new AbortController()
      abortRef.current = controller
      await uploadFileToStorage({
        url: active.upload.url,
        headers: active.upload.headers,
        file: selectedFile,
        signal: controller.signal,
        onProgress: (next) => {
          if (next.total > 0) {
            setProgress(
              Math.min(100, Math.round((next.loaded / next.total) * 100))
            )
          }
        },
      })

      setPhase("completing")
      const uploaded = await completeMedia(orgId, active.media.id)

      if (mode !== "create" && !sameTags(nextTags, uploaded.tags)) {
        try {
          const withTags = await updateMedia(orgId, uploaded.id, {
            tags: nextTags,
          })
          setCompleted(withTags)
          setPhase("done")
          onUploaded(withTags)
          return
        } catch (error) {
          if (isSessionInvalidError(error)) {
            onSessionInvalid()
            return
          }
          setCompleted(uploaded)
          setPhase("done")
          setFormError(
            "File uploaded, but tags could not be updated. Edit the media to update them."
          )
          return
        }
      }

      setCompleted(uploaded)
      setPhase("done")
      onUploaded(uploaded)
    } catch (error) {
      if (isSessionInvalidError(error)) {
        onSessionInvalid()
        return
      }
      if (error instanceof Error && error.name === "AbortError") {
        return
      }
      setPhase("idle")
      setFormError(mediaErrorMessage(error))
    } finally {
      abortRef.current = null
    }
  }

  function handleClose() {
    if (phase === "creating" || phase === "completing") {
      return
    }
    abortRef.current?.abort()
    if (completed) {
      onUploaded(completed)
      return
    }
    if (mode === "create" && session) {
      void deleteMedia(orgId, session.media.id).catch(() => undefined)
    }
    onClose()
  }

  const title =
    mode === "create"
      ? "Upload media"
      : mode === "replace"
        ? "Replace file"
        : "Retry upload"
  const description =
    mode === "create"
      ? "Choose a file, add its details, and upload it directly to storage."
      : mode === "replace"
        ? `The current file for “${media?.name ?? "this media"}” stays live until the replacement completes.`
        : `Resume the upload for “${media?.name ?? "this media"}”.`

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) {
          handleClose()
        }
      }}
    >
      <DialogContent className="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle className="font-display text-2xl tracking-tight">
            {title}
          </DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>

        <form
          onSubmit={handleSubmit}
          noValidate
          aria-busy={busy}
          className="flex flex-col gap-4"
        >
          <Field data-invalid={Boolean(errors.file)}>
            <FieldLabel htmlFor={fileId}>File</FieldLabel>
            <Input
              id={fileId}
              name="file"
              type="file"
              disabled={busy || session !== null}
              onChange={(event) => handleFile(event.target.files?.[0])}
              aria-invalid={Boolean(errors.file)}
            />
            <FieldDescription>
              Maximum 1 GiB. Uploads go directly to storage.
            </FieldDescription>
            <FieldError>{errors.file}</FieldError>
          </Field>

          {file ? (
            <Attachment
              state={
                phase === "uploading"
                  ? "uploading"
                  : phase === "completing"
                    ? "processing"
                    : phase === "done"
                      ? "done"
                      : "idle"
              }
            >
              <AttachmentMedia>
                <UploadIcon aria-hidden="true" />
              </AttachmentMedia>
              <AttachmentContent>
                <AttachmentTitle>{file.name}</AttachmentTitle>
                <AttachmentDescription>
                  {formatBytes(file.size)}
                </AttachmentDescription>
              </AttachmentContent>
            </Attachment>
          ) : null}

          {mode === "create" ? (
            <Field data-invalid={Boolean(errors.name)}>
              <FieldLabel htmlFor={nameId}>Name</FieldLabel>
              <Input
                id={nameId}
                name="name"
                value={name}
                onChange={(event) => {
                  setName(event.target.value)
                  setNameTouched(true)
                  clearError("name")
                }}
                disabled={busy}
                aria-invalid={Boolean(errors.name)}
              />
              <FieldError>{errors.name}</FieldError>
            </Field>
          ) : null}

          <Field data-invalid={Boolean(errors.tags)}>
            <FieldLabel htmlFor={tagsId}>
              Tags
              {extension ? (
                <Badge variant="outline" className="font-mono text-[10px]">
                  {extension}
                </Badge>
              ) : null}
            </FieldLabel>
            <TagInput
              id={tagsId}
              name="tags"
              value={finalTags}
              onChange={(nextTags) => {
                const cleaned = nextTags.filter(
                  (tag) => extension === "" || tag !== extension
                )
                setTags(extension === "" ? cleaned : [...cleaned, extension])
                clearError("tags")
              }}
              placeholder="video, marketing"
              disabled={busy}
              invalid={Boolean(errors.tags)}
            />
            <FieldDescription>
              The extension is always included. Add up to 19 more tags.
            </FieldDescription>
            <FieldError>{errors.tags}</FieldError>
          </Field>

          {mode === "create" ? (
            <>
              <Field orientation="horizontal">
                <div className="flex flex-1 flex-col gap-0.5">
                  <FieldLabel htmlFor={temporaryId}>Temporary file</FieldLabel>
                  <FieldDescription>
                    Permanent files stay until deleted.
                  </FieldDescription>
                </div>
                <Switch
                  id={temporaryId}
                  checked={temporary}
                  onCheckedChange={(checked) => {
                    setTemporary(checked)
                    clearError("expiresAt")
                  }}
                  disabled={busy}
                />
              </Field>

              {temporary ? (
                <Field data-invalid={Boolean(errors.expiresAt)}>
                  <FieldLabel htmlFor={expiryId}>Expiry</FieldLabel>
                  <Input
                    id={expiryId}
                    name="expiresAt"
                    type="datetime-local"
                    value={expiresAtLocal}
                    min={toDateTimeLocal(new Date().toISOString())}
                    onChange={(event) => {
                      setExpiresAtLocal(event.target.value)
                      clearError("expiresAt")
                    }}
                    disabled={busy}
                    aria-invalid={Boolean(errors.expiresAt)}
                  />
                  <FieldError>{errors.expiresAt}</FieldError>
                </Field>
              ) : null}
            </>
          ) : null}

          {phase === "uploading" ? (
            <Progress value={progress}>
              <ProgressLabel>Uploading</ProgressLabel>
              <ProgressValue>{(_, value) => `${value ?? 0}%`}</ProgressValue>
            </Progress>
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
              onClick={handleClose}
              disabled={phase === "creating" || phase === "completing"}
            >
              {completed ? "Close" : "Cancel"}
            </Button>
            {!completed ? (
              <Button
                type="submit"
                disabled={busy}
                className="w-full sm:w-auto"
              >
                {busy ? (
                  <>
                    <Spinner data-icon="inline-start" />
                    {phase === "creating"
                      ? "Preparing..."
                      : phase === "uploading"
                        ? `Uploading ${Math.round(progress)}%`
                        : "Completing..."}
                  </>
                ) : (
                  title
                )}
              </Button>
            ) : null}
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
