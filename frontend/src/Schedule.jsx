import React, { useState, useEffect } from 'react'
import { manual, scheduleFields } from './draft'
const date = new Intl.DateTimeFormat('en-IN', {
  timeZone: 'Asia/Kolkata',
  dateStyle: 'medium',
  timeStyle: 'short',
})
export function Schedule({ value = manual, change }) {
  const set = (fields) => change({ ...value, ...fields })
  let hint = 'You decide when to close voting.'
  try {
    const { durationMinutes, endsAt } = scheduleFields(value)
    if (durationMinutes) hint = 'Timer starts when you create the poll.'
    if (endsAt) hint = 'Closes ' + date.format(new Date(endsAt)) + ' IST'
  } catch (e) {
    hint = e.message
  }
  return (
    <section className="schedule82">
      <strong>Close Voting</strong>
      <div className="switch82" role="group" aria-label="Close voting">
        {Object.entries({ manual: 'Manually', timer: 'Timer', date: 'Date & Time' }).map(
          ([mode, name]) => (
            <button
              key={mode}
              type="button"
              aria-pressed={value.mode === mode}
              onClick={() => set({ mode })}
            >
              {name}
            </button>
          ),
        )}
      </div>
      {value.mode === 'timer' && (
        <div className="timer82">
          <input
            aria-label="Duration"
            type="number"
            min="1"
            max={525600 / value.unit}
            required
            value={value.value}
            onChange={(e) => set({ value: e.target.value })}
          />
          <select
            aria-label="Duration unit"
            value={value.unit}
            onChange={(e) => set({ unit: Number(e.target.value) })}
          >
            <option value="1">Minutes</option>
            <option value="60">Hours</option>
            <option value="1440">Days</option>
          </select>
        </div>
      )}
      {value.mode === 'date' && (
        <label>
          Closing date and time (IST)
          <input
            type="datetime-local"
            required
            value={value.at}
            onChange={(e) => set({ at: e.target.value })}
          />
        </label>
      )}
      <small>{hint}</small>
    </section>
  )
}
export function Deadline({ poll, live = false }) {
  const [now, set] = useState(Date.now)
  const active = poll.endsAt && poll.state !== 'closed'
  useEffect(() => {
    if (!active || !live) return
    const t = setInterval(() => set(Date.now()), 1000)
    return () => clearInterval(t)
  }, [active, live])
  if (!active) return null
  const end = new Date(poll.endsAt)
  const left = Math.ceil((end - now) / 1000)
  const remaining =
    left <= 0 ? 'Checking final status…' : Math.floor(left / 60) + 'm ' + (left % 60) + 's left'
  return (
    <div className="deadline82">
      <time dateTime={poll.endsAt}>Closes {date.format(end)} IST</time>
      {live && left <= 3600 && ' · ' + remaining}
    </div>
  )
}
