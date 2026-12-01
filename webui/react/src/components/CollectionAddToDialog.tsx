import { useEffect, useMemo, useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useAddSeriesToCollection, useCollectionMutations, useCollections } from '@/api/collectionHooks'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Separator } from '@/components/ui/separator'
import { errorMessage } from '@/lib/errors'
import { translatePlural } from '@/lib/plural'
import { useUiStore } from '@/stores/uiStore'

interface CollectionAddToDialogProps {
  open: boolean
  seriesIds: string[]
  onClose: () => void
}

function normalize(value: string): string {
  return value.normalize('NFD').replace(/\p{Diacritic}/gu, '').toLowerCase()
}

export function CollectionAddToDialog({ open, seriesIds, onClose }: CollectionAddToDialogProps) {
  const { t } = useTranslation()
  const locale = useUiStore((state) => state.locale)
  const [newCollection, setNewCollection] = useState('')
  const collections = useCollections({ page: 0, size: 1000 }, undefined, undefined, open)
  const mutations = useCollectionMutations()
  const addSeries = useAddSeriesToCollection()

  useEffect(() => {
    if (open) setNewCollection('')
  }, [open])

  const sorted = useMemo(
    () => [...(collections.data?.content ?? [])].sort((a, b) => b.lastModifiedDate.localeCompare(a.lastModifiedDate)),
    [collections.data?.content],
  )
  const duplicate = useMemo(
    () => sorted.some((item) => item.name.toLowerCase() === newCollection.trim().toLowerCase()),
    [newCollection, sorted],
  )
  const filtered = sorted.filter((item) => normalize(item.name).includes(normalize(newCollection.trim())))

  const create = async () => {
    if (!newCollection.trim() || duplicate) return
    await mutations.create.mutateAsync({ name: newCollection.trim(), ordered: false, seriesIds })
    onClose()
  }

  const addTo = async (collectionId: string, existing: string[]) => {
    await addSeries.mutateAsync({ collectionId, seriesIds: Array.from(new Set([...existing, ...seriesIds])) })
    onClose()
  }

  const busy = mutations.create.isPending || addSeries.isPending
  const error = mutations.create.error ?? addSeries.error

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>{t('dialog.add_to_collection.dialog_title')}</DialogTitle>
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
              // eslint-disable-next-line jsx-a11y/no-autofocus -- The opened dialog starts with choosing or creating a collection.
              autoFocus
              aria-label={t('dialog.add_to_collection.field_search_create')}
              placeholder={t('dialog.add_to_collection.field_search_create')}
              value={newCollection}
              onChange={(event) => setNewCollection(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter') void create()
              }}
              aria-invalid={duplicate}
            />
            {duplicate && (
              <p className="text-xs text-destructive">{t('dialog.add_to_collection.field_search_create_error')}</p>
            )}
          </div>
          <Button onClick={() => void create()} disabled={!newCollection.trim() || duplicate || busy}>
            {t('dialog.add_to_collection.button_create')}
          </Button>
        </div>
        <Separator />
        <div className="max-h-[50vh] space-y-0.5 overflow-y-auto">
          {filtered.map((collection) => (
            <button
              key={collection.id}
              type="button"
              disabled={busy}
              onClick={() => void addTo(collection.id, collection.seriesIds)}
              className="flex w-full cursor-pointer flex-col items-start rounded-xl px-3 py-2 text-left transition-colors hover:bg-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50"
            >
              <span className="text-sm font-medium text-foreground">{collection.name}</span>
              <span className="text-xs text-muted-foreground">
                {translatePlural(t, locale, 'dialog.add_to_collection.card_collection_subtitle', collection.seriesIds.length)}
              </span>
            </button>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
