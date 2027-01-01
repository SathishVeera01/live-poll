import { blank, types, formats } from './formats.js'

const key = (id) => 'live-poll:draft:v1:' + id
export function normalize(d) {
  const n = d.options.length
  if (d.multi && (d.min > n || d.max > n || (d.max && d.min > d.max)))
    return { ...d, min: 1, max: 0 }
  return d
}
export function loadDraft(id) {
  try {
    const saved = JSON.parse(localStorage.getItem(key(id)))
    if (!saved) return null
    const { time, d } = saved
    if (!Number.isFinite(time) || Date.now() - time > 7 * 86400000) {
      saveDraft(id, null)
      return null
    }
    if (
      !Object.hasOwn(types, d.kind) ||
      !Object.hasOwn(formats, d.format) ||
      !Array.isArray(d.options) ||
      d.options.length > 10 ||
      !d.options.every((v) => typeof v === 'string') ||
      (d.format !== 'weekday' && d.options.length < 2) ||
      !Object.entries(blank()).every(([k, v]) => typeof d[k] === typeof v) ||
      !Number.isInteger(d.min) ||
      !Number.isInteger(d.max) ||
      d.min < 1 ||
      d.max < 0 ||
      (d.schedule &&
        (!['manual', 'timer', 'date'].includes(d.schedule.mode) ||
          typeof d.schedule.at !== 'string' ||
          typeof d.schedule.value !== 'string' ||
          ![1, 60, 1440].includes(d.schedule.unit)))
    )
      return null
    return normalize(d)
  } catch {
    return null
  }
}
export function saveDraft(id, d) {
  try {
    if (d) localStorage.setItem(key(id), JSON.stringify({ time: Date.now(), d }))
    else localStorage.removeItem(key(id))
    return true
  } catch {
    return false
  }
}
export const manual = { mode: 'manual', value: '5', unit: 1, at: '' }
export function scheduleFields(s = manual, now = Date.now()) {
  if (s.mode === 'manual') return {}
  if (s.mode === 'timer') {
    const durationMinutes = Number(s.value) * s.unit
    if (!Number.isInteger(Number(s.value)) || durationMinutes < 1 || durationMinutes > 525600)
      throw Error('Use a whole number between 1 minute and 365 days.')
    return { durationMinutes }
  }
  const at = Date.parse(s.at + (s.at.length === 16 ? ':00' : '') + '+05:30')
  if (!Number.isFinite(at) || at <= now || at - now > 365 * 86400000)
    throw Error('Choose a future time within 365 days (IST).')
  return { endsAt: new Date(at).toISOString() }
}
