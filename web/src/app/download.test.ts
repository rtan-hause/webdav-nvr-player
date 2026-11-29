import { beforeEach, describe, expect, it } from 'vitest'
import type { Clip } from '../lib/api'
import { cutValid, isWhole, markCut, resetCut, setCut } from './download'
import { app } from './state'

// Picking a section of a 20 s clip, as the download panel and the i/o keys do.

const T0 = Date.UTC(2026, 10, 6, 8)
const CLIP: Clip = { id: 7, camera_id: 1, start: T0, end: T0 + 20_000, codec: 'H.264', width: 640, height: 360, size: 1, file: 'x.mp4', thumb: false }
const initial = app.get()

const cut = () => app.get().cut!
const at = (sec: number) => app.set({ t: T0 + sec * 1000 })

beforeEach(() => {
  app.set({ ...initial, cut: { clip: CLIP, start: 0, end: 20, busy: false } })
})

describe('picking a section to download', () => {
  it('starts as the whole clip', () => {
    expect(isWhole(cut())).toBe(true)
    expect(cutValid(cut())).toBe(true)
  })

  it('marks the middle 10 seconds at the playhead', () => {
    at(5)
    markCut('start')
    at(15)
    markCut('end')
    expect(cut()).toMatchObject({ start: 5, end: 15 })
    expect(isWhole(cut())).toBe(false)
  })

  it('keeps the section forwards when a mark crosses the other edge', () => {
    app.set({ cut: { ...cut(), start: 5, end: 10 } })
    at(12)
    markCut('start') // past the end: the end goes back to the clip's end
    expect(cut()).toMatchObject({ start: 12, end: 20 })
    at(3)
    markCut('end') // before the start: the start goes back to the clip's start
    expect(cut()).toMatchObject({ start: 0, end: 3 })
  })

  it('ignores marks while the playhead is outside the clip', () => {
    at(30)
    markCut('start')
    expect(cut()).toMatchObject({ start: 0, end: 20 })
  })

  it('keeps typed times inside the clip, and flags a backwards section', () => {
    setCut('end', 99)
    expect(cut().end).toBe(20)
    setCut('start', 18)
    setCut('end', 10)
    expect(cutValid(cut())).toBe(false)
    resetCut()
    expect(isWhole(cut())).toBe(true)
  })
})
