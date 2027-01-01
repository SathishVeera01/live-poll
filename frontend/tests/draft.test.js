import { test } from 'node:test'
import assert from 'node:assert/strict'
import { blank } from '../src/formats.js'
import { loadDraft, saveDraft, normalize, scheduleFields } from '../src/draft.js'

test('Top Three resets when two remain, valid settings survive', () => {
  const d = { ...blank(), multi: true, min: 3, max: 3 }
  assert.deepEqual(normalize(d), { ...d, min: 1, max: 0 })
  const valid = { ...d, options: ['A', 'B', 'C'] }
  assert.deepEqual(normalize(valid), valid)
})
test('Timer units and IST conversion are independent of browser zone', () => {
  assert.deepEqual(scheduleFields(), {})
  assert.deepEqual(scheduleFields({ mode: 'timer', value: '2', unit: 60 }), {
    durationMinutes: 120,
  })
  assert.throws(() => scheduleFields({ mode: 'timer', value: '366', unit: 1440 }))
  const date = { mode: 'date', at: '2027-01-02T09:00' }
  assert.deepEqual(scheduleFields(date, Date.parse('2027-01-01T00:00Z')), {
    endsAt: '2027-01-02T03:30:00.000Z',
  })
  assert.throws(() => scheduleFields(date, Date.parse('2027-01-02T03:30Z')))
})
test('Restore only the active creator draft, tolerate blocked or malformed storage', () => {
  const data = new Map()
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      setItem: (k, v) => data.set(k, v),
      getItem: (k) => data.get(k),
      removeItem: (k) => data.delete(k),
    },
  })
  const draft = { ...blank(), question: 'Lunch?', options: ['Pizza', 'Pasta'] }
  saveDraft('first', draft)
  assert.deepEqual(loadDraft('first'), draft)
  assert.equal(loadDraft('second'), null)
  const key = [...data.keys()][0]
  data.set(key, JSON.stringify({ time: Date.now() - 8 * 86400000, d: draft }))
  assert.equal(loadDraft('first'), null)
  data.set(key, 'broken')
  assert.equal(loadDraft('first'), null)
  saveDraft('first', null)
  assert.equal(data.size, 0)
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    get() {
      throw Error('blocked')
    },
  })
  assert.equal(loadDraft('first'), null)
  assert.equal(saveDraft('first', draft), false)
  delete globalThis.localStorage
})
