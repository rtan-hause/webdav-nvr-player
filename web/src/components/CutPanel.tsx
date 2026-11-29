import { useState } from 'react'
import { closeCut, cutValid, isWhole, markCut, playheadIn, resetCut, saveCut, setCut } from '../app/download'
import { app } from '../app/state'
import { fmtOffset, parseOffset } from '../lib/download'
import { useStore } from '../lib/store'
import { fmtTime } from '../lib/time'

// The download panel, a row in the dock under the transport: the clip, the
// section's start and end (typed as m:ss.s or marked at the playhead), its
// length, and Download. Under the video rather than over it, so it's never
// cut off on a phone's short video.

const small =
  'rounded-md border border-line bg-ink-1 px-2.5 py-1.5 text-sm font-medium hover:border-sodium hover:text-sodium focus-visible:outline-2 focus-visible:outline-sodium disabled:cursor-default disabled:opacity-40 disabled:hover:border-line disabled:hover:text-text'

export function CutPanel() {
  const cut = useStore(app, (s) => s.cut)
  const tz = useStore(app, (s) => s.tz)
  const camera = useStore(app, (s) => (s.cut ? (s.cameras.find((c) => c.id === s.cut?.clip.camera_id)?.name ?? '') : ''))
  // Whether the playhead is in this clip, so it can be marked.
  const here = useStore(app, (s) => (s.cut ? playheadIn(s.cut, s.t) !== null : false))
  if (!cut) return null

  const len = cut.end - cut.start
  const ok = cutValid(cut)
  return (
    <form
      role="group"
      aria-label="Download clip"
      className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-line px-3.5 py-2.5"
      onSubmit={(e) => {
        e.preventDefault()
        void saveCut()
      }}
    >
      <div className="flex min-w-0 flex-col leading-tight">
        <span className="font-display text-[13px] font-semibold tracking-[0.08em] uppercase">Download clip</span>
        <span className="truncate text-[13px] text-muted">
          {camera && `${camera} · `}
          {fmtTime(cut.clip.start + cut.start * 1000, tz)}
        </span>
      </div>
      <Edge label="Start" mark="i" value={cut.start} canMark={here} onChange={(v) => setCut('start', v)} onMark={() => markCut('start')} />
      <Edge label="End" mark="o" value={cut.end} canMark={here} onChange={(v) => setCut('end', v)} onMark={() => markCut('end')} />
      <span className={`font-mono text-sm tabular-nums ${ok ? 'text-muted' : 'text-warn'}`} aria-live="polite">
        {ok ? `${len.toFixed(1)} s${isWhole(cut) ? ' · whole clip' : ''}` : 'End must be after start'}
      </span>
      <div className="ml-auto flex items-center gap-2">
        {!isWhole(cut) && (
          <button type="button" className={small} onClick={resetCut} title="Select the whole clip again">
            Whole clip
          </button>
        )}
        <button type="button" className={small} onClick={closeCut} title="Close (Esc)">
          Cancel
        </button>
        <button
          type="submit"
          disabled={!ok || cut.busy}
          className="inline-flex items-center gap-2 rounded-md bg-sodium px-3 py-1.5 text-sm font-semibold text-sodium-ink hover:brightness-110 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-sodium disabled:cursor-default disabled:opacity-50 disabled:hover:brightness-100"
        >
          {cut.busy && <span aria-hidden className="size-3.5 animate-spin rounded-full border-2 border-sodium-ink/30 border-t-sodium-ink motion-reduce:animate-none" />}
          {cut.busy ? 'Preparing…' : 'Download'}
        </button>
      </div>
    </form>
  )
}

// One edge of the section: a time field (m:ss.s or seconds; applied on blur
// or Enter, put back if it isn't a time; phones get a number pad, so plain seconds work too) and a button to mark the playhead.
function Edge({ label, mark, value, canMark, onChange, onMark }: { label: string; mark: string; value: number; canMark: boolean; onChange: (v: number) => void; onMark: () => void }) {
  const [draft, setDraft] = useState<string | null>(null)
  const commit = () => {
    const v = draft === null ? null : parseOffset(draft)
    if (v !== null) onChange(v)
    setDraft(null)
  }
  return (
    <div className="flex items-center gap-1.5">
      <label className="flex items-center gap-1.5 text-sm text-muted">
        {label}
        <input
          type="text"
          inputMode="decimal"
          autoComplete="off"
          spellCheck={false}
          value={draft ?? fmtOffset(value)}
          onChange={(e) => setDraft(e.target.value)}
          onBlur={commit}
          onKeyDown={(e) => {
            if (e.key !== 'Enter') return
            e.preventDefault() // apply the time; don't download yet
            commit()
          }}
          className="w-[4.75rem] rounded-md border border-line bg-ink-1 px-2 py-1.5 font-mono text-sm text-text tabular-nums focus:border-sodium focus:outline-none"
        />
      </label>
      <button type="button" className={small} disabled={!canMark} onClick={onMark} title={canMark ? `Set the ${label.toLowerCase()} to the playhead (${mark})` : 'Move the playhead into this clip to mark it'}>
        Mark
      </button>
    </div>
  )
}
