import { apiBlobRequest } from '@/api/client'

function canvasBlob(canvas: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise(resolve => canvas.toBlob(blob => resolve(blob)))
}

export function withOriginalContentNegotiation(url: string): string {
  const resolved = new URL(url, window.location.origin)
  resolved.searchParams.set('contentNegotiation', 'false')
  return resolved.toString()
}

export async function fetchFileFromUrl(url: string, name: string, defaultType = 'image/jpeg'): Promise<File> {
  const data = await apiBlobRequest(url)
  return new File([data], name, { type: data.type || defaultType })
}

export async function resizeImageFile(imageFile: File, maxWidth = 500, maxHeight = 500): Promise<File> {
  try {
    const canvas = document.createElement('canvas')
    const context = canvas.getContext('2d')
    if (!context) return imageFile

    const image = new Image()
    const objectUrl = URL.createObjectURL(imageFile)
    image.src = objectUrl
    try {
      await image.decode()
    } finally {
      URL.revokeObjectURL(objectUrl)
    }

    let width = image.width
    let height = image.height
    if (width > height) {
      if (width > maxWidth) {
        height = height * (maxWidth / width)
        width = maxWidth
      }
    } else if (height > maxHeight) {
      width = width * (maxHeight / height)
      height = maxHeight
    }

    canvas.width = Math.max(1, Math.round(width))
    canvas.height = Math.max(1, Math.round(height))
    context.drawImage(image, 0, 0, canvas.width, canvas.height)
    const blob = await canvasBlob(canvas)
    if (blob) {
      return new File([blob], imageFile.name || 'poster', {
        type: blob.type || imageFile.type || 'image/jpeg',
        lastModified: Date.now(),
      })
    }
  } catch {
    // Canvas or codec failures fall back to the original image below.
  }
  return imageFile
}

function safeFileName(value: string): string {
  return value.replace(/[\\/:*?"<>|]+/g, '_')
}

export async function downloadUrlAsFile(url: string, fileName: string): Promise<void> {
  const blob = await apiBlobRequest(url)
  const objectUrl = URL.createObjectURL(blob)
  try {
    const anchor = document.createElement('a')
    anchor.href = objectUrl
    anchor.download = safeFileName(fileName)
    anchor.rel = 'noopener'
    document.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
  } finally {
    window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000)
  }
}
