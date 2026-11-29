import { fetchDownload, type Clip } from '../lib/api'
import { saveFile } from '../lib/download'
import { app, clipAtPlayhead, shownClip, toast, type Cut } from './state'

// Downloading the clip at the playhead, whole or a section of it. The section
// is in seconds into the clip: typed, or marked at the playhead (i and o),
// and drawn on the clip's scrub bar while the panel is open.

/** The shortest section worth saving, in seconds. */
export const MIN_CUT = 1

const length = (c: Clip) => (c.end - c.start) / 1000

export const isWhole = (cut: Cut) => cut.start <= 0 && cut.end >= length(cut.clip)
export const cutValid = (cut: Cut) => cut.end - cut.start >= MIN_CUT

/** Opens the download panel for the clip on screen (or at the playhead), all of it selected. */
export function openCut() {
  const s = app.get()
  const clip = shownClip(s) ?? clipAtPlayhead(s)
  if (!clip) return toast('No clip at the playhead to download')
  app.set({ cut: { clip, start: 0, end: length(clip), busy: false } })
}

export const closeCut = () => app.set({ cut: null })
export const toggleCut = () => (app.get().cut ? closeCut() : openCut())

/** Moves the section's start or end, kept inside the clip. */
export function setCut(edge: 'start' | 'end', sec: number) {
  app.set((s) => {
    if (!s.cut) return {}
    const v = Math.min(Math.max(0, sec), length(s.cut.clip))
    return { cut: { ...s.cut, [edge]: v } }
  })
}

/** Where the playhead is in the cut's clip, in seconds, or null when it's elsewhere. */
export function playheadIn(cut: Cut, t: number): number | null {
  if (t < cut.clip.start || t > cut.clip.end) return null
  return (t - cut.clip.start) / 1000
}

/**
 * Marks the playhead as the section's start or end. If that leaves the
 * section too short (or backwards), the other edge goes back to the clip's
 * own end or start.
 */
export function markCut(edge: 'start' | 'end') {
  const s = app.get()
  const pos = s.cut && playheadIn(s.cut, s.t)
  if (!s.cut || pos === null) return
  const cut = { ...s.cut, [edge]: pos }
  if (cut.end - cut.start < MIN_CUT) {
    if (edge === 'start') cut.end = length(cut.clip)
    else cut.start = 0
  }
  app.set({ cut })
}

export const resetCut = () => app.set((s) => (s.cut ? { cut: { ...s.cut, start: 0, end: length(s.cut.clip) } } : {}))

/** Downloads the picked section (the whole clip when it's all selected) and closes the panel. */
export async function saveCut() {
  const cut = app.get().cut
  if (!cut || cut.busy || !cutValid(cut)) return
  const same = (c: Cut | null): c is Cut => c?.clip.id === cut.clip.id
  app.set((s) => (same(s.cut) ? { cut: { ...s.cut, busy: true } } : {}))
  try {
    const { blob, name } = await fetchDownload(cut.clip.id, isWhole(cut) ? undefined : { start: cut.start, end: cut.end })
    saveFile(blob, name)
    toast(`Downloaded ${name}`)
    if (same(app.get().cut)) closeCut()
  } catch (e) {
    toast(`Couldn’t download the clip: ${e instanceof Error ? e.message : String(e)}`)
    app.set((s) => (same(s.cut) ? { cut: { ...s.cut, busy: false } } : {}))
  }
}
