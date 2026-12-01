import { useTranslation } from 'react-i18next'

import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'

export interface ReaderShortcutHelpItem {
  display: string
  descriptionKey: string
}

export interface ReaderShortcutHelpCategory {
  title: string
  shortcuts: ReaderShortcutHelpItem[]
}

interface ShortcutHelpDialogProps {
  open: boolean
  categories: ReaderShortcutHelpCategory[]
  onClose: () => void
}

export function ShortcutHelpDialog({ open, categories, onClose }: ShortcutHelpDialogProps) {
  const { t } = useTranslation()

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="max-w-5xl">
        <DialogHeader>
          <DialogTitle>{t('reader.shortcut_help')}</DialogTitle>
        </DialogHeader>
        <div className="grid grid-cols-1 gap-6 md:grid-cols-3">
          {categories.map((category) => (
            <div key={category.title}>
              <h3 className="mb-2 text-center text-sm font-semibold text-foreground">{category.title}</h3>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('dialog.shortcut_help.label_key')}</TableHead>
                    <TableHead>{t('dialog.shortcut_help.label_description')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {category.shortcuts.map((shortcut) => (
                    <TableRow key={`${category.title}-${shortcut.display}-${shortcut.descriptionKey}`}>
                      <TableCell className="whitespace-nowrap">
                        <kbd className="rounded border border-border bg-background px-1.5 py-0.5 font-mono text-xs text-foreground">
                          {shortcut.display}
                        </kbd>
                      </TableCell>
                      <TableCell>{t(shortcut.descriptionKey)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
