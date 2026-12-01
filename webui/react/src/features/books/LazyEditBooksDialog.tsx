import { lazy, type ComponentProps } from 'react'

import { DeferredDialog } from '@/components/DeferredDialog'

const EditBooksDialog = lazy(() =>
  import('./EditBooksDialog').then((module) => ({ default: module.EditBooksDialog })),
)

export function LazyEditBooksDialog(props: ComponentProps<typeof EditBooksDialog>) {
  return (
    <DeferredDialog open={props.open} onClose={props.onClose}>
      <EditBooksDialog {...props} />
    </DeferredDialog>
  )
}
