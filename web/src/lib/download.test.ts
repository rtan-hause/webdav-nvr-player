import { describe, expect, it } from 'vitest'
import { filenameFrom, fmtOffset, parseOffset } from './download'

describe('offsets into a clip', () => {
  it('formats as m:ss.s', () => {
    expect(fmtOffset(0)).toBe('0:00.0')
    expect(fmtOffset(5)).toBe('0:05.0')
    expect(fmtOffset(187.53)).toBe('3:07.5')
    expect(fmtOffset(59.96)).toBe('1:00.0')
    expect(fmtOffset(-2)).toBe('0:00.0')
  })

  it('reads minutes and seconds, or plain seconds', () => {
    expect(parseOffset('1:05.5')).toBe(65.5)
    expect(parseOffset('0:07')).toBe(7)
    expect(parseOffset(' 65.5 ')).toBe(65.5)
    expect(parseOffset('12')).toBe(12)
    expect(parseOffset('.5')).toBe(0.5)
    expect(parseOffset('3.')).toBe(3)
    for (const bad of ['', 'abc', '1:60', '-3', '1:2:3', '1,5']) expect(parseOffset(bad), bad).toBeNull()
  })

  it('round-trips', () => {
    for (const s of [0, 4.2, 59.9, 61.3, 600]) expect(parseOffset(fmtOffset(s))).toBe(s)
  })
})

describe('filenameFrom', () => {
  it('reads the name Go’s mime.FormatMediaType writes', () => {
    expect(filenameFrom('attachment; filename="Front Door_2026-11-06_21-58-57.mp4"')).toBe('Front Door_2026-11-06_21-58-57.mp4')
    expect(filenameFrom('attachment; filename=Garage_2026-11-06_21-58-57.mp4')).toBe('Garage_2026-11-06_21-58-57.mp4')
    expect(filenameFrom("attachment; filename*=utf-8''Caf%C3%A9_2026-11-06_21-58-57.mp4")).toBe('Café_2026-11-06_21-58-57.mp4')
    expect(filenameFrom('attachment; filename="say \\"hi\\".mp4"')).toBe('say "hi".mp4')
  })

  it('is null without one', () => {
    expect(filenameFrom(null)).toBeNull()
    expect(filenameFrom('attachment')).toBeNull()
  })
})
