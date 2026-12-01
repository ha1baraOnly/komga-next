import { useEffect, useRef, useState, type Ref } from 'react'
import { Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export interface PosterManagerHandle {
  /** Apply queued poster operations in order: uploads, selection, deletions. */
  commit: () => Promise<void>
}

interface ThumbnailRef {
  id: string
  selected: boolean
}

interface PosterManagerProps {
  /** Reset transient state whenever this flips back to true (dialog reopened). */
  open: boolean
  thumbnails: ThumbnailRef[] | undefined
  imageUrl: (thumbnailId: string) => string
  upload: (input: { file: File; selected: boolean }) => Promise<unknown>
  select: (thumbnailId: string) => Promise<unknown>
  remove: (thumbnailId: string) => Promise<unknown>
  ref?: Ref<PosterManagerHandle>
}

interface UploadItem {
  file: File
  preview: string
}

/**
 * Entity-agnostic poster management grid (upload/select/delete), shared by the
 * collection/readlist/series/book/oneshot edit dialogs. Poster operations are
 * queued locally and only hit the API when the parent dialog saves, via the
 * imperative `commit` handle — one confirm click saves form + poster together.
 */
export function PosterManager({ open, thumbnails, imageUrl, upload, select, remove, ref }: PosterManagerProps) {
  const { t } = useTranslation()
  const [uploads, setUploads] = useState<UploadItem[]>([])
  const [deleteQueue, setDeleteQueue] = useState<string[]>([])
  const [selected, setSelected] = useState<string | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const uploadsRef = useRef<UploadItem[]>([])
  uploadsRef.current = uploads

  useEffect(() => {
    if (!open) return
    setUploads((current) => {
      for (const item of current) URL.revokeObjectURL(item.preview)
      return []
    })
    setDeleteQueue([])
    setSelected(null)
  }, [open])

  useEffect(() => {
    if (!open || !thumbnails) return
    setSelected((current) => current ?? thumbnails.find((thumbnail) => thumbnail.selected)?.id ?? null)
  }, [open, thumbnails])

  // Revoke only on unmount; revoking on every upload change would break the
  // previews that are still on screen.
  useEffect(
    () => () => {
      for (const item of uploadsRef.current) URL.revokeObjectURL(item.preview)
    },
    [],
  )

  // Ref-as-prop (React 19): parent dialogs trigger the queued operations when
  // their own confirm button fires, so form fields and poster changes save together.
  useEffect(() => {
    if (!ref) return undefined
    const handle: PosterManagerHandle = {
      commit: async () => {
        for (const item of uploads) {
          await upload({ file: item.file, selected: selected === `upload:${item.file.name}` })
        }
        if (selected && !selected.startsWith('upload:')) {
          await select(selected)
        }
        for (const thumbnailId of deleteQueue) {
          await remove(thumbnailId)
        }
      },
    }
    if (typeof ref === 'function') {
      ref(handle)
      return () => {
        ref(null)
      }
    }
    ref.current = handle
    return () => {
      if (ref.current === handle) ref.current = null
    }
  })

  const addFiles = (files: FileList | null) => {
    if (!files) return
    const next = Array.from(files).map((file) => ({ file, preview: URL.createObjectURL(file) }))
    setUploads((current) => [...current, ...next])
    if (!selected && next[0]) setSelected(`upload:${next[0].file.name}`)
  }

  return (
    <div className="flex flex-col gap-4">
      <Button variant="outline" size="sm" onClick={() => fileInputRef.current?.click()} className="self-start">
        {t('common.choose_image')}
      </Button>
      <input
        ref={fileInputRef}
        hidden
        type="file"
        accept="image/*"
        multiple
        onChange={(event) => addFiles(event.target.files)}
      />
      <div className="grid grid-cols-3 gap-3 sm:grid-cols-5">
        {uploads.map((item) => {
          const key = `upload:${item.file.name}`
          return (
            <div
              key={key}
              className={cn(
                'relative overflow-hidden rounded-xl border-2',
                selected === key ? 'border-primary' : 'border-border',
              )}
            >
              <button
                type="button"
                aria-label={t('a11y.select_poster', { name: item.file.name })}
                aria-pressed={selected === key}
                onClick={() => setSelected(key)}
                className="block w-full cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <img src={item.preview} alt="" className="aspect-[2/3] w-full object-cover" />
              </button>
              <Button
                variant="secondary"
                size="icon-xs"
                aria-label={t('a11y.remove_poster', { name: item.file.name })}
                onClick={() => {
                  URL.revokeObjectURL(item.preview)
                  setUploads((current) => current.filter((entry) => entry !== item))
                  if (selected === key) setSelected(null)
                }}
                className="absolute right-1 top-1 bg-popover/90 text-foreground hover:bg-popover"
              >
                <Trash2 className="size-3.5" />
              </Button>
            </div>
          )
        })}
        {(thumbnails ?? []).map((thumbnail, index) => {
          const marked = deleteQueue.includes(thumbnail.id)
          const name = t('a11y.poster_number', { number: index + 1 })
          return (
            <div
              key={thumbnail.id}
              className={cn(
                'relative overflow-hidden rounded-xl border-2',
                selected === thumbnail.id ? 'border-primary' : 'border-border',
                marked && 'opacity-40',
              )}
            >
              <button
                type="button"
                aria-label={t('a11y.select_poster', { name })}
                aria-pressed={selected === thumbnail.id}
                onClick={() => setSelected(thumbnail.id)}
                className="block w-full cursor-pointer rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <img src={imageUrl(thumbnail.id)} alt="" loading="lazy" className="aspect-[2/3] w-full object-cover" />
              </button>
              <Button
                variant="secondary"
                size="icon-xs"
                aria-label={t('a11y.remove_poster', { name })}
                aria-pressed={marked}
                onClick={() =>
                  setDeleteQueue((current) =>
                    current.includes(thumbnail.id)
                      ? current.filter((id) => id !== thumbnail.id)
                      : [...current, thumbnail.id],
                  )
                }
                className="absolute right-1 top-1 bg-popover/90 text-foreground hover:bg-popover"
              >
                <Trash2 className="size-3.5" />
              </Button>
            </div>
          )
        })}
      </div>
    </div>
  )
}
