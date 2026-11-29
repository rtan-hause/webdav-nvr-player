// Helpers for downloading a clip or a section of one.

const pad2 = (n: number) => String(n).padStart(2, '0')

/** Seconds into a clip as "m:ss.s": 5 → "0:05.0", 187.53 → "3:07.5". */
export function fmtOffset(sec: number): string {
  const tenths = Math.round(Math.max(0, sec) * 10)
  const s = Math.floor(tenths / 10)
  return `${Math.floor(s / 60)}:${pad2(s % 60)}.${tenths % 10}`
}

/** Reads "1:05.5", "0:07", "65.5" or "65" as seconds; null if it isn't a time. */
export function parseOffset(text: string): number | null {
  const m = /^(?:(\d+):)?(\d+(?:\.\d*)?|\.\d+)$/.exec(text.trim())
  if (!m) return null
  const sec = Number(m[2])
  if (m[1] !== undefined && sec >= 60) return null
  return Number(m[1] ?? 0) * 60 + sec
}

/** The file name in a Content-Disposition header (filename* preferred), or null. */
export function filenameFrom(disposition: string | null): string | null {
  if (!disposition) return null
  const ext = /filename\*\s*=\s*utf-8''([^;]+)/i.exec(disposition)
  if (ext) {
    try {
      return decodeURIComponent(ext[1].trim())
    } catch {
      // fall back to the plain name
    }
  }
  const plain = /filename\s*=\s*(?:"((?:[^"\\]|\\.)*)"|([^;\s]+))/i.exec(disposition)
  if (!plain) return null
  return plain[1] !== undefined ? plain[1].replace(/\\(.)/g, '$1') : plain[2]
}

/** Hands a downloaded file to the browser to save. */
export function saveFile(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.style.display = 'none'
  document.body.append(a)
  a.click()
  a.remove()
  // Some browsers read the blob after click() returns; give them time before freeing it.
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
