import { useEffect, useMemo, useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useReadLists } from '@/api/collectionHooks'
import { useAddBooksToReadList, useReadListMutations } from '@/api/readlistHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { useUiStore } from '@/stores/uiStore'

interface ReadListAddToDialogProps {
  open: boolean
  bookIds: string[]
  onClose: () => void
}

function normalize(value: string): string {
  return value.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
}

export function ReadListAddToDialog({ open, bookIds, onClose }: ReadListAddToDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const [newReadList, setNewReadList] = useState('')
  const readLists = useReadLists({ page: 0, size: 1000 }, undefined, undefined, open)
  const mutations = useReadListMutations()
  const addBooks = useAddBooksToReadList()

  useEffect(() => {
    if (open) setNewReadList('')
  }, [open])

  const sorted = useMemo(
    () => [...(readLists.data?.content ?? [])].sort((a, b) => b.lastModifiedDate.localeCompare(a.lastModifiedDate)),
    [readLists.data?.content],
  )
  const duplicate = sorted.some((item) => item.name.toLowerCase() === newReadList.trim().toLowerCase())
  const filtered = sorted.filter((item) => normalize(item.name).includes(normalize(newReadList.trim())))

  const create = async () => {
    if (!newReadList.trim() || duplicate) return
    await mutations.create.mutateAsync({ name: newReadList.trim(), bookIds })
    onClose()
  }

  const addTo = async (readListId: string, existing: string[]) => {
    await addBooks.mutateAsync({ readListId, bookIds: Array.from(new Set([...existing, ...bookIds])) })
    onClose()
  }

  const busy = mutations.create.isPending || addBooks.isPending
  const error = mutations.create.error ?? addBooks.error

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.add_to_readlist.dialog_title')}</DialogTitle>
        </DialogHeader>
        {error && (
          <Alert variant="destructive">
            <AlertCircle />
            <AlertDescription>{errorMessage(error, t('common.error'))}</AlertDescription>
          </Alert>
        )}
        <div className="flex items-start gap-2">
          <div className="flex-1 space-y-1">
            <Input
              // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened dialog starts with choosing or creating a read list.
              autoFocus
              aria-label={t('dialog.add_to_readlist.field_search_create')}
              placeholder={t('dialog.add_to_readlist.field_search_create')}
              value={newReadList}
              onChange={(event) => setNewReadList(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') void create()
              }}
              aria-invalid={duplicate}
            />
            {duplicate && (
              <p className="text-xs text-destructive">{t('dialog.add_to_readlist.field_search_create_error')}</p>
            )}
          </div>
          <Button onClick={() => void create()} disabled={!newReadList.trim() || duplicate || busy}>
            {t('dialog.add_to_readlist.button_create')}
          </Button>
        </div>
        <Separator />
        <div className="max-h-[50vh] space-y-0.5 overflow-y-auto">
          {filtered.map((readList) => (
            <button
              key={readList.id}
              type="button"
              disabled={busy}
              onClick={() => void addTo(readList.id, readList.bookIds)}
              className="flex w-full cursor-pointer flex-col items-start rounded-xl px-3 py-2 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              <span className="text-sm font-medium text-foreground">{readList.name}</span>
              <span className="text-xs text-muted-foreground">
                {translatePlural(t, locale, 'dialog.add_to_readlist.card_readlist_subtitle', readList.bookIds.length)}
              </span>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
