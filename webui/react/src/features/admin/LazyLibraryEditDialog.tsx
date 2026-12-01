import { lazy, type ComponentProps } from 'react'

import { DeferredDialog } from '@/components/DeferredDialog'

const LibraryEditDialog = lazy(() =>
  import('./LibraryEditDialog').then((module) => ({ default: module.LibraryEditDialog })),
)

export function LazyLibraryEditDialog(props: ComponentProps<typeof LibraryEditDialog>) {
  return (
    <DeferredDialog open={props.open} onClose={props.onClose}>
      <LibraryEditDialog {...props} />
    </DeferredDialog>
  )
}
