import { useTranslation } from 'react-i18next'

import { ConfirmationDialog } from '@/components/ConfirmationDialog'
import { escapeHtml } from '@/lib/html'

interface DeleteConfirmationDialogProps {
  open: boolean
  /** i18n key prefix of the entity deletion messages, for example `dialog.delete_book`. */
  dialogKey: string
  /** How many entities are being deleted. Counts above one use the multiple warning. */
  count: number
  /** File or folder name interpolated into the single-entity warning. */
  name?: string
  busy?: boolean
  onConfirm: () => void
  onClose: () => void
}

/**
 * Komga's shared delete confirmation: warning body explaining the deletion cannot be undone.
 * Unlike upstream the confirmation checkbox is intentionally omitted, so the confirm button
 * is always enabled.
 */
export function DeleteConfirmationDialog({ open, dialogKey, count, name, busy, onConfirm, onClose }: DeleteConfirmationDialogProps) {
  const { t } = useTranslation()
  const single = count === 1 && Boolean(name)
  const title = single ? t(`${dialogKey}.dialog_title`) : t([`${dialogKey}.dialog_title_multiple`, `${dialogKey}.dialog_title`])
  const rawBody = single
    ? t(`${dialogKey}.warning_html`, { name: escapeHtml(name ?? '') })
    : t(`${dialogKey}.warning_multiple_html`, { count })
  // The legacy templates bold both the entity name and the "cannot be undone" warning.
  // Keep only the name bold: strip every <b> tag, then re-wrap the escaped entity name.
  const unbolded = rawBody.replace(/<\/?b>/g, '')
  const escapedName = single ? escapeHtml(name ?? '') : ''
  const body = escapedName ? unbolded.split(escapedName).join(`<b>${escapedName}</b>`) : unbolded
  return (
    <ConfirmationDialog
      open={open}
      title={title}
      description={<span dangerouslySetInnerHTML={{ __html: body }} />}
      confirmLabel={t(`${dialogKey}.button_confirm`)}
      destructive
      busy={busy}
      onConfirm={onConfirm}
      onClose={onClose}
    />
  )
}
