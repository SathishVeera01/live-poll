import { request } from './api.js'

// Keep the throttle across client-side navigation. No credentials or typed
// content are stored. Only the age of a trusted interaction is sent.
let batch
export function forgetActivity() {
  batch = undefined
}

export function trackActivity(userId, idleMinutes, onExpired) {
  const interval = Math.min(300000, (idleMinutes || 30) * 10000)
  if (batch?.userId !== userId) batch = { userId, due: 0, last: null }
  const state = batch
  let timer,
    disposed = false
  const visible = () => document.visibilityState === 'visible' && document.hasFocus()
  function flush() {
    clearTimeout(timer)
    timer = undefined
    if (disposed || batch !== state || state.last === null || !visible()) return
    const now = Date.now()
    const ageMs = Math.max(0, now - state.last)
    if (ageMs > interval) {
      state.last = null
      return
    }
    if (now < state.due) {
      timer = setTimeout(flush, state.due - now)
      return
    }
    state.last = null
    state.due = now + interval
    request('/auth/activity', { ageMs }).catch((err) => {
      if (batch !== state) return
      if (err.status === 401) {
        forgetActivity()
        if (!disposed) onExpired()
      } else {
        // A fresh user action may retry after a short network backoff.
        state.due = Math.min(state.due, Date.now() + 5000)
      }
    })
  }
  function activity(e) {
    if (!e.isTrusted || !visible() || e.target?.closest?.('[data-session-action]')) return
    state.last = Date.now()
    if (state.last >= state.due || !timer) flush()
  }
  // Listen to input that initiates scrolling. Layout changes and scrollIntoView
  // can also generate scroll events and must never keep a session alive.
  const events = [
    'wheel',
    'touchstart',
    'touchmove',
    'pointerdown',
    'click',
    'keydown',
    'input',
    'change',
  ]
  const options = { capture: true, passive: true }
  for (const type of events) document.addEventListener(type, activity, options)
  flush()
  return () => {
    disposed = true
    clearTimeout(timer)
    for (const type of events) document.removeEventListener(type, activity, true)
  }
}
