import { Fragment, useState, type ReactNode } from 'react'
import { ChevronDown, ChevronUp, ExternalLink } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link as RouterLink } from 'react-router'

import type { AlternateTitleDto, WebLinkDto } from '@/api/types'
import { Badge } from '@/components/ui/badge'
import { Progress } from '@/components/ui/progress'
import { isSafeWebLink } from '@/lib/links'
import { cn } from '@/lib/utils'

interface DetailPosterProps {
  src: string
  alt: string
  unread?: boolean
  unreadCount?: number
  progress?: number
  caption?: ReactNode
  unavailable?: boolean
}

export function DetailPoster({
  src,
  alt,
  unread = false,
  unreadCount,
  progress,
  caption,
  unavailable = false,
}: DetailPosterProps) {
  return (
    <div className="mx-auto w-[148px] shrink-0 sm:mx-0 sm:w-[172px] md:w-[190px]">
      <div
        className={cn(
          'relative aspect-[2/3] overflow-hidden rounded-2xl bg-popover ring-1 ring-border/70 shadow-(--komga-elevation-2)',
          unavailable && 'opacity-50 grayscale',
        )}
      >
        <img src={src} alt={alt} className="block size-full object-cover" />
        {unread && (
          <div className="pointer-events-none absolute right-2.5 top-2.5 z-2 size-[11px] rounded-full bg-warning shadow-[0_0_0_2px_rgba(17,17,27,0.72),0_2px_6px_rgba(0,0,0,0.35)]" />
        )}
        {unreadCount !== undefined && unreadCount > 0 && (
          <div className="pointer-events-none absolute right-2 top-2 z-2 min-w-6 rounded-full bg-warning px-1.5 py-0.5 text-center text-[11.5px] font-bold leading-tight text-warning-foreground shadow-md">
            {unreadCount > 99 ? '99+' : unreadCount}
          </div>
        )}
        {progress !== undefined && progress > 0 && (
          <Progress
            aria-hidden="true"
            value={Math.round(progress * 100)}
            className="absolute inset-x-0 bottom-0 z-3 h-1.5 rounded-none bg-black/55"
          />
        )}
      </div>
      {caption && <div className="mt-2 text-center text-xs text-muted-foreground">{caption}</div>}
    </div>
  )
}

export function DetailFactRow({ items, className }: { items: (ReactNode | false | null | undefined)[]; className?: string }) {
  const visible = items.filter((item): item is ReactNode => Boolean(item))
  if (visible.length === 0) return null
  return (
    <div className={cn('flex flex-wrap items-center gap-x-2 gap-y-1.5 text-sm text-muted-foreground', className)}>
      {visible.map((item, index) => (
        <Fragment key={index}>
          {index > 0 && (
            <span aria-hidden className="select-none text-muted-foreground/45">
              ·
            </span>
          )}
          <span className="inline-flex items-center">{item}</span>
        </Fragment>
      ))}
    </div>
  )
}

export function DetailAlternateSubtitle({ titles, limit = 2 }: { titles: AlternateTitleDto[]; limit?: number }) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  if (titles.length === 0) return null

  const hiddenCount = titles.length - limit
  const visible = expanded || hiddenCount <= 0 ? titles : titles.slice(0, limit)

  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
      {visible.map((alternate, index) => (
        <Fragment key={`${alternate.label}-${alternate.title}`}>
          {index > 0 && (
            <span aria-hidden className="select-none text-muted-foreground/45">
              ·
            </span>
          )}
          <span className="inline-flex items-baseline gap-1.5">
            {alternate.label && (
              <span className="rounded bg-muted px-1 py-px text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
                {alternate.label}
              </span>
            )}
            <span>{alternate.title}</span>
          </span>
        </Fragment>
      ))}
      {hiddenCount > 0 && (
        <button
          type="button"
          onClick={() => setExpanded((value) => !value)}
          className="cursor-pointer font-medium text-primary hover:underline"
        >
          {expanded ? t('detail.show_less') : t('detail.show_all_items', { count: hiddenCount })}
        </button>
      )}
    </div>
  )
}

export function DetailSectionCard({
  title,
  children,
  className,
}: {
  title?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={cn('rounded-2xl border border-border/65 bg-card/55 px-4 py-3.5 sm:px-5 sm:py-4', className)}>
      {title && <h3 className="mb-2.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{title}</h3>}
      <dl className="flex flex-col gap-2">{children}</dl>
    </section>
  )
}

export function DetailRow({ label, children }: { label: ReactNode; children: ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-1 sm:grid-cols-[76px_1fr] sm:items-baseline sm:gap-x-3">
      <dt className="text-xs font-medium text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-sm text-foreground">{children}</dd>
    </div>
  )
}

export interface DetailChipItem {
  key: string
  label: string
  to?: string
  muted?: boolean
}

export function DetailChipList({ items, limit = 10 }: { items: DetailChipItem[]; limit?: number }) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  if (items.length === 0) return null

  const hiddenCount = items.length - limit
  const shown = expanded || hiddenCount <= 0 ? items : items.slice(0, limit)

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {shown.map((chip) =>
        chip.to ? (
          <Badge
            key={chip.key}
            variant="outline"
            asChild
            className={cn(
              'h-6 px-2 py-0 text-xs font-normal transition-colors hover:border-primary/50 hover:bg-accent/50',
              chip.muted && 'border-dashed text-muted-foreground',
            )}
          >
            <RouterLink to={chip.to}>{chip.label}</RouterLink>
          </Badge>
        ) : (
          <Badge
            key={chip.key}
            variant="outline"
            className={cn('h-6 px-2 py-0 text-xs font-normal', chip.muted && 'border-dashed text-muted-foreground')}
          >
            {chip.label}
          </Badge>
        ),
      )}
      {hiddenCount > 0 && (
        <button
          type="button"
          onClick={() => setExpanded((value) => !value)}
          className="inline-flex cursor-pointer items-center gap-0.5 rounded-lg px-2 py-0.5 text-xs font-medium text-primary transition-colors hover:bg-accent/50"
        >
          {expanded ? t('detail.show_less') : t('detail.show_all_items', { count: hiddenCount })}
        </button>
      )}
    </div>
  )
}

export function DetailAuthorsRows({
  groupedAuthors,
  linkFor,
  maxVisibleRoles = 4,
}: {
  groupedAuthors: [string, string[]][]
  linkFor: (role: string, name: string) => string
  maxVisibleRoles?: number
}) {
  const { t } = useTranslation()
  const [expanded, setExpanded] = useState(false)
  if (groupedAuthors.length === 0) return null

  const hiddenRoles = groupedAuthors.length - maxVisibleRoles
  const visible = expanded || hiddenRoles <= 0 ? groupedAuthors : groupedAuthors.slice(0, maxVisibleRoles)

  return (
    <>
      {visible.map(([role, names]) => (
        <DetailRow key={role} label={t(`author_roles.${role}`, role)}>
          <DetailChipList
            limit={8}
            items={names.map((name) => ({
              key: `${role}-${name}`,
              label: name,
              to: linkFor(role, name),
            }))}
          />
        </DetailRow>
      ))}
      {hiddenRoles > 0 && (
        <div className="grid grid-cols-1 sm:grid-cols-[76px_1fr] sm:gap-x-3">
          <dt className="sr-only">{t('detail.credits')}</dt>
          <dd className="pt-0.5 sm:col-start-2">
            <button
              type="button"
              onClick={() => setExpanded((value) => !value)}
              className="inline-flex cursor-pointer items-center gap-1 whitespace-nowrap text-xs font-medium text-primary hover:underline"
            >
              {expanded ? (
                <>
                  <ChevronUp className="size-3.5" />
                  {t('detail.show_less')}
                </>
              ) : (
                <>
                  <ChevronDown className="size-3.5" />
                  {t('detail.show_more_roles', { count: hiddenRoles })}
                </>
              )}
            </button>
          </dd>
        </div>
      )}
    </>
  )
}

export function DetailLinkChips({ links }: { links: WebLinkDto[] }) {
  if (links.length === 0) return null
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {links.map((link) =>
        isSafeWebLink(link.url) ? (
          <Badge
            key={`${link.label}-${link.url}`}
            variant="outline"
            asChild
            className="h-6 px-2 py-0 text-xs font-normal transition-colors hover:border-primary/50 hover:bg-accent/50"
          >
            <a href={link.url} target="_blank" rel="noreferrer">
              <span>{link.label}</span>
              <ExternalLink className="size-3 text-muted-foreground" />
            </a>
          </Badge>
        ) : (
          <Badge key={`${link.label}-${link.url}`} variant="outline" className="h-6 px-2 py-0 text-xs font-normal text-muted-foreground">
            {link.label}
          </Badge>
        ),
      )}
    </div>
  )
}
