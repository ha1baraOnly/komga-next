import { useCallback, useState } from 'react'

export function useFilterDictionaryIntent() {
  const [requested, setRequested] = useState(false)
  const request = useCallback(() => setRequested(true), [])
  return { enabled: requested, request }
}
