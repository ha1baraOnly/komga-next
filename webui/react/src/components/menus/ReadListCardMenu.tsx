import { useState } from 'react'
import { MoreVertical } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useReadListMutations } from '@/api/readlistHooks'
import type { ReadListDto } from '@/api/types'
import { DeleteConfirmationDialog } from '@/components/DeleteConfirmationDialog'
import { useCardSharedData } from '@/components/cardSharedData'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { errorMessage } from '@/lib/errors'

interface ReadListCardMenuProps {
  readList: ReadListDto
}

export function ReadListCardMenu({ readList }: ReadListCardMenuProps) {
  const { t } = useTranslation()
  const { user } = useCardSharedData()
  const mutations = useReadListMutations(readList.id)

  const [confirmDelete, setConfirmDelete] = useState(false)

  const isAdmin = user?.roles.includes('ADMIN') ?? false
  if (!isAdmin) return null

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            aria-label={t('common.actions')}
            onClick={(event) => event.stopPropagation()}
            className="inline-flex size-7 cursor-pointer items-center justify-center rounded-full bg-(--komga-cover-scrim) text-white backdrop-blur-xs transition-colors hover:bg-(--komga-cover-scrim-hover) focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <MoreVertical className="size-4" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem variant="destructive" onSelect={() => setConfirmDelete(true)}>
            {t('menu.delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <DeleteConfirmationDialog
        open={confirmDelete}
        dialogKey="dialog.delete_readlist"
        count={1}
        name={readList.name}
        busy={mutations.remove.isPending}
        onClose={() => setConfirmDelete(false)}
        onConfirm={() =>
          mutations.remove.mutate(undefined, {
            onSuccess: () => setConfirmDelete(false),
            onError: (cause) => {
              setConfirmDelete(false)
              toast.error(errorMessage(cause, t('common.error')))
            },
          })
        }
      />
    </>
  )
}
