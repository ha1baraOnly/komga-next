import logoUrl from '@/assets/logo.svg'

export function BrandMark({ height = 40 }: { height?: number }) {
  return <img src={logoUrl} alt="Komga" style={{ height, width: 'auto' }} />
}
