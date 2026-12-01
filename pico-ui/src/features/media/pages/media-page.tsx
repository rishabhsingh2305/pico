import { useCallback, useEffect, useState } from "react"
import { useNavigate, useParams, useSearchParams } from "react-router"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { CircleAlertIcon, ImagesIcon, PlusIcon } from "lucide-react"

import { queryKeys } from "@/app/query-keys"
import { PageHeader } from "@/components/page-header"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Spinner } from "@/components/ui/spinner"
import { useSession } from "@/features/auth/auth-provider"
import { isSessionInvalidError, type Session } from "@/features/auth/session"
import { useOrgWorkspace } from "@/features/orgs/layouts/org-workspace-layout"
import { DeleteMediaDialog } from "@/features/media/components/delete-media-dialog"
import { EditMediaDialog } from "@/features/media/components/edit-media-dialog"
import { MediaFilterForm } from "@/features/media/components/media-filter-form"
import { MediaGrid } from "@/features/media/components/media-grid"
import { MediaPreviewDialog } from "@/features/media/components/media-preview-dialog"
import {
  UploadMediaDialog,
  type MediaUploadMode,
} from "@/features/media/components/upload-media-dialog"
import { MEDIA_PAGE_SIZE, deleteMedia, listMedia } from "@/features/media/api"
import { mediaErrorMessage } from "@/features/media/error-message"
import type { Media, MediaPage } from "@/features/media/types"
import { usePageTitle } from "@/hooks/use-page-title"

type LoadStatus = "forbidden" | "loading" | "error" | "ready"

type UploadTarget = {
  media: Media
  mode: Extract<MediaUploadMode, "replace" | "retry">
}

const EMPTY_PAGE: MediaPage = { items: [], nextOffset: null }

export function MediaPage() {
  const session = useSession()
  return <MediaView session={session} />
}

function MediaView({ session }: { session: Session }) {
  const { orgId = "" } = useParams<{ orgId: string }>()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const queryClient = useQueryClient()
  const {
    org,
    roles,
    isOwner,
    canViewMedia,
    sessionInvalid: workspaceSessionInvalid,
  } = useOrgWorkspace()

  const [tags, setTags] = useState<string[]>([])
  const [offset, setOffset] = useState(0)
  const [isCreateOpen, setIsCreateOpen] = useState(
    () => searchParams.get("new") === "1"
  )
  const [uploadTarget, setUploadTarget] = useState<UploadTarget | null>(null)
  const [editing, setEditing] = useState<Media | null>(null)
  const [preview, setPreview] = useState<Media | null>(null)
  const [deleting, setDeleting] = useState<Media | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [actionError, setActionError] = useState("")

  const canWrite =
    isOwner || roles.includes("media.editor") || roles.includes("media.admin")
  const canDelete = isOwner || roles.includes("media.admin")

  const mediaQuery = useQuery({
    queryKey: queryKeys.media(session.userId, orgId, tags, offset),
    queryFn: () => listMedia(orgId, tags, offset),
    enabled: canViewMedia,
  })

  const page = mediaQuery.data ?? EMPTY_PAGE
  const status: LoadStatus = !canViewMedia
    ? "forbidden"
    : mediaQuery.isPending
      ? "loading"
      : mediaQuery.isError
        ? "error"
        : "ready"
  const error = mediaQuery.isError ? mediaErrorMessage(mediaQuery.error) : ""
  const hasFilters = tags.length > 0

  usePageTitle("Media · Pico")

  const sessionInvalid = useCallback(() => {
    workspaceSessionInvalid()
  }, [workspaceSessionInvalid])

  useEffect(() => {
    if (mediaQuery.error && isSessionInvalidError(mediaQuery.error)) {
      sessionInvalid()
    }
  }, [mediaQuery.error, sessionInvalid])

  const invalidateMedia = useCallback(() => {
    void queryClient.invalidateQueries({
      queryKey: queryKeys.mediaRoot(session.userId, orgId),
    })
  }, [orgId, queryClient, session.userId])

  function handleCreateOpenChange(open: boolean) {
    setIsCreateOpen(open)
    if (!open && searchParams.has("new")) {
      const next = new URLSearchParams(searchParams)
      next.delete("new")
      setSearchParams(next, { replace: true })
    }
  }

  function handleCreated() {
    handleCreateOpenChange(false)
    setActionError("")
    setOffset(0)
    invalidateMedia()
  }

  function handleUploaded() {
    setUploadTarget(null)
    setActionError("")
    invalidateMedia()
  }

  async function handleDelete() {
    if (!deleting) {
      return
    }
    setBusyId(deleting.id)
    setActionError("")
    try {
      await deleteMedia(orgId, deleting.id)
      const nextOffset =
        page.items.length === 1 && offset > 0
          ? Math.max(0, offset - MEDIA_PAGE_SIZE)
          : offset
      setDeleting(null)
      if (nextOffset !== offset) {
        setOffset(nextOffset)
      }
      invalidateMedia()
    } catch (deleteError) {
      if (isSessionInvalidError(deleteError)) {
        sessionInvalid()
        return
      }
      setDeleting(null)
      setActionError(mediaErrorMessage(deleteError))
    } finally {
      setBusyId(null)
    }
  }

  function handleToggleTag(tag: string) {
    setTags((current) =>
      current.includes(tag)
        ? current.filter((item) => item !== tag)
        : [...current, tag]
    )
    setOffset(0)
  }

  function clearFilters() {
    setTags([])
    setOffset(0)
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        eyebrow="Media library"
        title="Media"
        description={`Upload and manage files for ${org.name}. Media is public to anyone with its URL.`}
        actions={
          canWrite ? (
            <Button
              type="button"
              className="h-10 px-4 text-xs font-semibold tracking-[0.14em] uppercase"
              onClick={() => setIsCreateOpen(true)}
            >
              <PlusIcon data-icon="inline-start" />
              Upload media
            </Button>
          ) : null
        }
      />

      {status === "forbidden" ? (
        <Card>
          <CardContent className="flex flex-col gap-4 py-8">
            <Alert>
              <CircleAlertIcon aria-hidden="true" />
              <AlertDescription>
                You do not have access to media in this organization.
              </AlertDescription>
            </Alert>
            <div>
              <Button
                type="button"
                variant="outline"
                onClick={() => navigate(`/orgs/${orgId}`)}
              >
                Back to organization
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : (
        <>
          {page.items.length > 0 || tags.length > 0 ? (
            <MediaFilterForm
              tags={tags}
              onTagsChange={(nextTags) => {
                setTags(nextTags)
                setOffset(0)
              }}
              onClear={clearFilters}
            />
          ) : null}

          {actionError ? (
            <Alert variant="destructive">
              <CircleAlertIcon aria-hidden="true" />
              <AlertDescription>{actionError}</AlertDescription>
            </Alert>
          ) : null}

          {status === "loading" ? (
            <Card>
              <CardContent className="flex items-center justify-center gap-2 py-12 text-sm text-muted-foreground">
                <Spinner />
                Loading media...
              </CardContent>
            </Card>
          ) : null}

          {status === "error" ? (
            <Card>
              <CardContent className="flex flex-col gap-4 py-6">
                <Alert variant="destructive">
                  <CircleAlertIcon aria-hidden="true" />
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
                <div className="flex gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => void mediaQuery.refetch()}
                  >
                    Try again
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => navigate(`/orgs/${orgId}`)}
                  >
                    Back to organization
                  </Button>
                </div>
              </CardContent>
            </Card>
          ) : null}

          {status === "ready" && page.items.length === 0 ? (
            <Empty className="border border-dashed py-14">
              <EmptyMedia variant="icon">
                <ImagesIcon aria-hidden="true" />
              </EmptyMedia>
              <EmptyHeader>
                <EmptyTitle>
                  {hasFilters ? "No media matches these tags" : "No media yet"}
                </EmptyTitle>
                <EmptyDescription>
                  {hasFilters
                    ? "Remove a tag or clear the filter."
                    : canWrite
                      ? "Upload images, video, HTML, JavaScript, or any other file."
                      : "No media has been uploaded in this organization yet."}
                </EmptyDescription>
              </EmptyHeader>
              {canWrite && !hasFilters ? (
                <EmptyContent>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => setIsCreateOpen(true)}
                  >
                    <PlusIcon data-icon="inline-start" />
                    Upload media
                  </Button>
                </EmptyContent>
              ) : null}
            </Empty>
          ) : null}

          {status === "ready" && page.items.length > 0 ? (
            <>
              <MediaGrid
                items={page.items}
                activeTags={tags}
                canWrite={canWrite}
                canDelete={canDelete}
                busyId={busyId}
                onToggleTag={handleToggleTag}
                onPreview={setPreview}
                onEdit={setEditing}
                onReplace={(media) =>
                  setUploadTarget({ media, mode: "replace" })
                }
                onRetry={(media) => setUploadTarget({ media, mode: "retry" })}
                onDelete={setDeleting}
              />

              <nav
                aria-label="Media pagination"
                className="flex items-center justify-end gap-2"
              >
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={offset === 0}
                  onClick={() =>
                    setOffset(Math.max(0, offset - MEDIA_PAGE_SIZE))
                  }
                >
                  Previous
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={page.nextOffset === null}
                  onClick={() => {
                    if (page.nextOffset !== null) {
                      setOffset(page.nextOffset)
                    }
                  }}
                >
                  Next
                </Button>
              </nav>
            </>
          ) : null}
        </>
      )}

      {isCreateOpen && canViewMedia && canWrite ? (
        <UploadMediaDialog
          orgId={orgId}
          mode="create"
          onClose={() => handleCreateOpenChange(false)}
          onUploaded={handleCreated}
          onSessionInvalid={sessionInvalid}
        />
      ) : null}

      {uploadTarget ? (
        <UploadMediaDialog
          key={`${uploadTarget.mode}-${uploadTarget.media.id}`}
          orgId={orgId}
          mode={uploadTarget.mode}
          media={uploadTarget.media}
          onClose={() => setUploadTarget(null)}
          onUploaded={handleUploaded}
          onSessionInvalid={sessionInvalid}
        />
      ) : null}

      {editing ? (
        <EditMediaDialog
          orgId={orgId}
          media={editing}
          onUpdated={() => {
            setEditing(null)
            setActionError("")
            invalidateMedia()
          }}
          onCancel={() => setEditing(null)}
          onSessionInvalid={sessionInvalid}
        />
      ) : null}

      <MediaPreviewDialog media={preview} onClose={() => setPreview(null)} />

      <DeleteMediaDialog
        media={deleting}
        deleting={deleting !== null && busyId === deleting.id}
        onCancel={() => setDeleting(null)}
        onConfirm={() => void handleDelete()}
      />
    </div>
  )
}
