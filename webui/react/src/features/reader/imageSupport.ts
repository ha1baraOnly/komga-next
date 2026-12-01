// Browser feature probes for image formats that may need server-side conversion.
export type ReaderImageFeature = 'webp' | 'jxl' | 'avif'

const FEATURE_DATA: Record<ReaderImageFeature, string> = {
  webp: 'data:image/webp;base64,UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA',
  jxl: 'data:image/jxl;base64,/woIELASCAgQAFwASxLFgkWAHL0xqnCBCV0qDp901Te/5QM=',
  avif: 'data:image/avif;base64,AAAAIGZ0eXBhdmlmAAAAAGF2aWZtaWYxbWlhZk1BMUIAAADybWV0YQAAAAAAAAAoaGRscgAAAAAAAAAAcGljdAAAAAAAAAAAAAAAAGxpYmF2aWYAAAAADnBpdG0AAAAAAAEAAAAeaWxvYwAAAABEAAABAAEAAAABAAABGgAAAB0AAAAoaWluZgAAAAAAAQAAABppbmZlAgAAAAABAABhdjAxQ29sb3IAAAAAamlwcnAAAABLaXBjbwAAABRpc3BlAAAAAAAAAAIAAAACAAAAEHBpeGkAAAAAAwgICAAAAAxhdjFDgQ0MAAAAABNjb2xybmNseAACAAIAAYAAAAAXaXBtYQAAAAAAAAABAAEEAQKDBAAAACVtZGF0EgAKCBgANogQEAwgMg8f8D///8WfhwB8+ErK42A=',
}

export function checkReaderImageSupport(feature: ReaderImageFeature): Promise<boolean> {
  return new Promise((resolve) => {
    const image = new Image()
    image.onload = () => resolve(image.width > 0 && image.height > 0)
    image.onerror = () => resolve(false)
    image.src = FEATURE_DATA[feature]
  })
}

export async function detectReaderImageSupport(): Promise<ReaderImageFeature[]> {
  const entries = await Promise.all(
    (Object.keys(FEATURE_DATA) as ReaderImageFeature[]).map(async feature => [feature, await checkReaderImageSupport(feature)] as const),
  )
  return entries.filter(([, supported]) => supported).map(([feature]) => feature)
}
