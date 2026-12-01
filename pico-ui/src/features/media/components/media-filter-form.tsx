import { useId } from "react"

import { TagInput } from "@/components/tag-input"
import { Button } from "@/components/ui/button"
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field"

type MediaFilterFormProps = {
  tags: string[]
  onTagsChange: (tags: string[]) => void
  onClear: () => void
}

export function MediaFilterForm({
  tags,
  onTagsChange,
  onClear,
}: MediaFilterFormProps) {
  const id = useId()
  const tagsId = `${id}-tags`
  const helpId = `${id}-tags-help`

  return (
    <div className="flex flex-col gap-3 border-y border-border py-4 sm:flex-row sm:items-end">
      <Field className="sm:min-w-0 sm:flex-1">
        <FieldLabel
          htmlFor={tagsId}
          className="text-label text-muted-foreground uppercase"
        >
          Filter tags (any)
        </FieldLabel>
        <TagInput
          id={tagsId}
          name="mediaTags"
          value={tags}
          onChange={onTagsChange}
          placeholder="mp4, html, marketing"
          describedBy={helpId}
        />
        <FieldDescription id={helpId}>
          Include the extension tag to filter by file type.
        </FieldDescription>
      </Field>

      <Button
        type="button"
        variant="ghost"
        className="w-fit self-end"
        onClick={onClear}
        disabled={tags.length === 0}
      >
        Clear
      </Button>
    </div>
  )
}
