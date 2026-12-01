import { lazy, type ComponentProps } from 'react'

import { DeferredDialog } from '@/components/DeferredDialog'

const BulkEditBooksDialog = lazy(() =>
  import('./BulkEditBooksDialog').then((module) => ({ default: module.BulkEditBooksDialog })),
)

export function LazyBulkEditBooksDialog(props: ComponentProps<typeof BulkEditBooksDialog>) {
  return (
    <DeferredDialog open={props.open} onClose={props.onClose}>
      <BulkEditBooksDialog {...props} />
    </DeferredDialog>
  )
}
