import { lazy, type ComponentProps } from 'react'

import { DeferredDialog } from '@/components/DeferredDialog'

const EditSeriesDialog = lazy(() =>
  import('./EditSeriesDialog').then((module) => ({ default: module.EditSeriesDialog })),
)

export function LazyEditSeriesDialog(props: ComponentProps<typeof EditSeriesDialog>) {
  return (
    <DeferredDialog open={props.open} onClose={props.onClose}>
      <EditSeriesDialog {...props} />
    </DeferredDialog>
  )
}
