import { lazy, type ComponentProps } from 'react'

import { DeferredDialog } from '@/components/DeferredDialog'

const EditOneshotDialog = lazy(() =>
  import('./EditOneshotDialog').then((module) => ({ default: module.EditOneshotDialog })),
)

export function LazyEditOneshotDialog(props: ComponentProps<typeof EditOneshotDialog>) {
  return (
    <DeferredDialog open={props.open} onClose={props.onClose}>
      <EditOneshotDialog {...props} />
    </DeferredDialog>
  )
}
