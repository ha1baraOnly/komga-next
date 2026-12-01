import { useEffect, useMemo, useRef, useState } from 'react'
import { AlertCircle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useCollectionMutations, useCollections, useCollectionThumbnails } from '@/api/collectionHooks'
import type { CollectionDto } from '@/api/types'
import { PosterManager, type PosterManagerHandle } from '@/components/PosterManager'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { errorMessage } from '@/lib/errors'
import { apiUrl } from '@/lib/urls'

interface CollectionEditDialogProps {
  open: boolean
  collection: CollectionDto
  onClose: () => void
}

export function CollectionEditDialog({ open, collection, onClose }: CollectionEditDialogProps) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<'general' | 'poster'>('general')
  const [name, setName] = useState(collection.name)
  const [ordered, setOrdered] = useState(collection.ordered)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const posterRef = useRef<PosterManagerHandle>(null)

  const collections = useCollections({ page: 0, size: 1000 }, undefined, undefined, open)
  const thumbnails = useCollectionThumbnails(collection.id, open)
  const mutations = useCollectionMutations(collection.id)

  useEffect(() => {
    if (!open) return
    setTab('general')
    setName(collection.name)
    setOrdered(collection.ordered)
    setError(null)
  }, [collection.id, collection.name, collection.ordered, open])

  const nameError = useMemo(() => {
    if (!name.trim()) return t('common.required')
    const duplicate = collections.data?.content.some(
      (item) => item.id !== collection.id && item.name.toLowerCase() === name.trim().toLowerCase(),
    )
    return duplicate ? t('dialog.add_to_collection.field_search_create_error') : ''
  }, [collections.data?.content, collection.id, name, t])

  const confirm = async () => {
    if (nameError) return
    setSaving(true)
    try {
      await posterRef.current?.commit()
      await mutations.update.mutateAsync({ name: name.trim(), ordered })
      onClose()
    } catch (cause) {
      setError(errorMessage(cause, t('common.error')))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('dialog.edit_collection.dialog_title')}</DialogTitle>
        </DialogHeader>

        <Tabs value={tab} onValueChange={(value) => setTab(value as 'general' | 'poster')} className="flex flex-col gap-4">
          <TabsList>
            <TabsTrigger value="general">{t('dialog.edit_collection.tab_general')}</TabsTrigger>
            <TabsTrigger value="poster">{t('dialog.edit_collection.tab_poster')}</TabsTrigger>
          </TabsList>

          {(error || mutations.update.isError) && (
            <Alert variant="destructive">
              <AlertCircle />
              <AlertDescription>{error ?? errorMessage(mutations.update.error, t('common.error'))}</AlertDescription>
            </Alert>
          )}

          <TabsContent value="poster" forceMount className={tab === 'poster' ? 'mt-0 block' : 'hidden'}>
            <PosterManager
              ref={posterRef}
              open={open}
              thumbnails={thumbnails.data}
              imageUrl={(thumbnailId) => apiUrl(`/api/v1/collections/${collection.id}/thumbnails/${thumbnailId}`)}
              upload={(input) => mutations.uploadThumbnail.mutateAsync(input)}
              select={(thumbnailId) => mutations.selectThumbnail.mutateAsync(thumbnailId)}
              remove={(thumbnailId) => mutations.deleteThumbnail.mutateAsync(thumbnailId)}
            />
          </TabsContent>

          <TabsContent value="general" forceMount className={tab === 'general' ? 'mt-0 flex flex-col gap-4' : 'hidden'}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="collection-name">{t('dialog.edit_collection.field_name', { defaultValue: 'Name' })}</Label>
              <Input
                id="collection-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                aria-invalid={Boolean(nameError)}
              />
              {nameError && <p className="text-xs text-destructive">{nameError}</p>}
            </div>

            <div className="flex flex-col gap-2">
              <span className="text-sm text-muted-foreground">{t('dialog.edit_collection.label_ordering')}</span>
              <Label htmlFor="collection-ordered" className="cursor-pointer font-normal">
                <Checkbox
                  id="collection-ordered"
                  checked={ordered}
                  onCheckedChange={(checked) => setOrdered(checked === true)}
                />
                <span>{t('dialog.edit_collection.field_manual_ordering')}</span>
              </Label>
            </div>
          </TabsContent>
        </Tabs>

        <DialogFooter>
          <Button variant="ghost" onClick={onClose} disabled={saving}>
            {t('dialog.edit_collection.button_cancel')}
          </Button>
          <Button onClick={() => void confirm()} disabled={saving || Boolean(nameError)}>
            {t('dialog.edit_collection.button_confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
