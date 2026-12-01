import { useState } from 'react'
import { Check } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { PageHashAction, PageHashKnownDto, PageHashUnknownDto } from '@/api/pageHashes'
import { pageHashKnownThumbnailUrl, pageHashUnknownThumbnailUrl } from '@/api/pageHashes'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Dialog, DialogContent, DialogTitle } from '@/components/ui/dialog'
import { formatBytes } from '@/lib/format'
import { translatePlural } from '@/lib/plural'

function actionVariant(action: PageHashAction): 'destructive' | 'warning' | 'outline' {
  switch (action) {
    case 'DELETE_AUTO':
      return 'destructive'
    case 'DELETE_MANUAL':
      return 'warning'
    default:
      return 'outline'
  }
}

interface CardLayoutProps {
  thumbnailUrl: string
  onImageClick: () => void
  info: React.ReactNode
  actions: React.ReactNode
}

function CardLayout({ thumbnailUrl, onImageClick, info, actions }: CardLayoutProps) {
  const { t } = useTranslation()
  return (
    <Card className="flex w-full max-w-[480px] flex-col overflow-hidden py-0 sm:flex-row">
      <button
        type="button"
        onClick={onImageClick}
        aria-label={t('a11y.zoom_in')}
        className="mx-auto mt-3 shrink-0 self-center cursor-zoom-in focus-visible:outline-2 focus-visible:outline-ring sm:mx-0 sm:ml-2 sm:mt-0"
      >
        <img
          src={thumbnailUrl}
          alt=""
          loading="lazy"
          className="block h-[210px] w-[140px] object-contain"
        />
      </button>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex-1 p-4">{info}</div>
        <div className="flex flex-wrap gap-1 px-2 pb-2">{actions}</div>
      </div>
    </Card>
  )
}

/** Zoomed image preview dialog shared by both card types (legacy parity). */
export function PageHashImageDialog({ url, open, onClose }: { url: string | undefined; open: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-5xl p-0" showCloseButton={false}>
        <DialogTitle className="sr-only">{t('a11y.zoom_out')}</DialogTitle>
        {url && (
          <button type="button" onClick={onClose} aria-label={t('a11y.zoom_out')} className="block cursor-zoom-out">
            <img src={url} alt="" className="block max-h-[85vh] max-w-full object-contain" />
          </button>
        )}
      </DialogContent>
    </Dialog>
  )
}

interface KnownCardProps {
  hash: PageHashKnownDto
  onImageClick: () => void
  onMatchesClick: () => void
  onActionChange: (action: PageHashAction) => void
  onDeleteMatches: () => void
  busy?: boolean
}

export function PageHashKnownCard({ hash, onImageClick, onMatchesClick, onActionChange, onDeleteMatches, busy }: KnownCardProps) {
  const { t, i18n } = useTranslation()
  const [deleteRequested, setDeleteRequested] = useState(false)

  const matchesLabel = translatePlural(t, i18n.language, 'duplicate_pages.matches_n', hash.matchCount)

  return (
    <CardLayout
      thumbnailUrl={pageHashKnownThumbnailUrl(hash.hash)}
      onImageClick={onImageClick}
      info={
        <div className="flex flex-col gap-2">
          <div>
            <Badge variant={actionVariant(hash.action)}>{t(`enums.page_hash_action.${hash.action}`)}</Badge>
          </div>
          <p className="text-sm">{hash.size ? formatBytes(hash.size) : t('duplicate_pages.unknown_size')}</p>
          <Button size="sm" variant="outline" className="self-start" disabled={hash.matchCount === 0} onClick={onMatchesClick}>
            {matchesLabel}
          </Button>
          <div className="flex flex-col gap-0.5 text-sm">
            {hash.deleteCount > 0 && <p>{t('duplicate_pages.deleted_count', { count: hash.deleteCount })}</p>}
            {!!hash.size && hash.deleteCount > 0 && (
              <p>{t('duplicate_pages.saved_size', { size: formatBytes(hash.size * hash.deleteCount) })}</p>
            )}
            {!!hash.size && hash.matchCount > 0 && (
              <p>{t('duplicate_pages.delete_to_save', { size: formatBytes(hash.size * hash.matchCount) })}</p>
            )}
          </div>
        </div>
      }
      actions={
        <>
          {hash.action === 'DELETE_MANUAL' && (
            <Button
              size="sm"
              variant="ghost"
              className={deleteRequested ? 'text-success' : 'text-primary'}
              disabled={hash.matchCount === 0 || busy}
              onClick={() => {
                setDeleteRequested(true)
                onDeleteMatches()
              }}
            >
              {deleteRequested && <Check className="size-4" />}
              {t('duplicate_pages.action_delete_matches')}
            </Button>
          )}
          {hash.action !== 'IGNORE' && (
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => onActionChange('IGNORE')}>
              {t('duplicate_pages.action_ignore')}
            </Button>
          )}
          {hash.action !== 'DELETE_MANUAL' && (
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => onActionChange('DELETE_MANUAL')}>
              {t('duplicate_pages.action_delete_manual')}
            </Button>
          )}
          {hash.action !== 'DELETE_AUTO' && (
            <Button size="sm" variant="ghost" disabled={busy || !hash.size} onClick={() => onActionChange('DELETE_AUTO')}>
              {t('duplicate_pages.action_delete_auto')}
            </Button>
          )}
        </>
      }
    />
  )
}

interface UnknownCardProps {
  hash: PageHashUnknownDto
  onImageClick: () => void
  onMatchesClick: () => void
  onActionChange: (action: PageHashAction) => void
  busy?: boolean
}

export function PageHashUnknownCard({ hash, onImageClick, onMatchesClick, onActionChange, busy }: UnknownCardProps) {
  const { t, i18n } = useTranslation()

  const matchesLabel = translatePlural(t, i18n.language, 'duplicate_pages.matches_n', hash.matchCount)

  return (
    <CardLayout
      thumbnailUrl={pageHashUnknownThumbnailUrl(hash.hash, 500)}
      onImageClick={onImageClick}
      info={
        <div className="flex flex-col gap-2">
          <p className="text-sm">{hash.size ? formatBytes(hash.size) : t('duplicate_pages.unknown_size')}</p>
          <Button size="sm" variant="outline" className="self-start" onClick={onMatchesClick}>
            {matchesLabel}
          </Button>
          {!!hash.size && hash.matchCount > 0 && (
            <p className="text-sm">{t('duplicate_pages.delete_to_save', { size: formatBytes(hash.size * hash.matchCount) })}</p>
          )}
        </div>
      }
      actions={
        <>
          <Button size="sm" variant="ghost" disabled={busy} onClick={() => onActionChange('IGNORE')}>
            {t('duplicate_pages.action_ignore')}
          </Button>
          <Button size="sm" variant="ghost" disabled={busy} onClick={() => onActionChange('DELETE_MANUAL')}>
            {t('duplicate_pages.action_delete_manual')}
          </Button>
          <Button size="sm" variant="ghost" disabled={busy || !hash.size} onClick={() => onActionChange('DELETE_AUTO')}>
            {t('duplicate_pages.action_delete_auto')}
          </Button>
        </>
      }
    />
  )
}
