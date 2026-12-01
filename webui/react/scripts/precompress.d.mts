export interface PrecompressionTotals {
  files: number
  sourceBytes: number
  gzipBytes: number
  brotliBytes: number
}

export function precompress(directory: string, minimumBytes?: number): Promise<PrecompressionTotals>
