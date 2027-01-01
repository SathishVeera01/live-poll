import test from 'node:test'
import assert from 'node:assert/strict'
import { summary, csv, textReport, percent } from '../src/report.js'
import { templates, blank, paste, instruction, standing } from '../src/formats.js'
function poll(a, b, state = 'open') {
  return {
    state,
    question: 'Test',
    total: a + b,
    options: [
      { label: 'Alpha', count: a },
      { label: 'Beta', count: b },
    ],
    myChoice: 'PRIVATE',
  }
}
test('Empty, tie, lead and final results', () => {
  assert.equal(percent(0, 0), 0)
  assert.match(summary(poll(0, 0)), /first vote/)
  assert.match(summary(poll(0, 0, 'closed')), /without votes/)
  assert.match(summary(poll(1, 1)), /tied.*1 vote each/)
  assert.match(summary(poll(2, 1)), /Alpha leads by 1 vote/)
  assert.match(summary(poll(1, 4, 'closed')), /Beta finished first by 3 votes/)
  assert.match(textReport(poll(1, 0), 'Live'), /1 vote\n/)
})
test('Public exports, formula protection and CSV quoting', () => {
  const p = poll(3, 1)
  p.question = '=1+2'
  p.options[0].label = 'He said "yes", twice'
  const output = csv(p, 'Delayed')
  assert.ok(output.includes("'=1+2"))
  assert.ok(output.includes('He said ""yes"", twice'))
  assert.ok(output.includes('"75"'))
  assert.doesNotMatch(output + textReport(p, 'Live'), /PRIVATE/)
})
test('Templates leave dates and the Yes/No question for the creator', () => {
  assert.equal(templates.length, 14)
  for (const [title, q, preset] of templates) {
    const t = { ...blank(), ...preset }
    assert.ok((q || title === 'Yes or No') && q.length <= 200)
    assert.ok(t.options.length >= 2 && t.options.length <= 10)
    if ((t.kind === 'choice' && t.format === 'text') || t.kind === 'ranking') {
      assert.ok(t.options.every((x) => x.trim() && x.length <= 100))
      assert.equal(new Set(t.options).size, t.options.length)
    }
  }
})
test('Paste into empty slots or replace, never silently truncate', () => {
  assert.deepEqual(paste(['', ''], 'dosa', true), ['dosa', ''])
  assert.deepEqual(paste(['A', 'B', 'C', 'D', 'E'], 'dosa', false), ['dosa', ''])
  assert.deepEqual(paste(['dosa', ''], 'idly', true), ['dosa', 'idly'])
  assert.throws(() => paste(['Dosa', 'Rice'], 'dosa', true), /already/)
  assert.deepEqual(paste(['Yes', '', 'No'], ' A \nB', true), ['Yes', 'A', 'No', 'B'])
  assert.deepEqual(paste(['Yes', 'No'], ' A \nB', false), ['A', 'B'])
  assert.throws(() => paste(['Yes', 'No'], ' yes', true))
  assert.throws(() => paste([], Array.from({ length: 11 }, (_, i) => i).join('\n'), false))
})
test('Results distinguish voters from points and selections', () => {
  const p = { ...poll(7, 6), total: 10, rules: { min: 2, max: 2 } }
  assert.equal(instruction(p), 'Select exactly 2')
  assert.match(textReport(p, 'Live'), /70%/)
  p.rules = { kind: 'ranking' }
  assert.match(csv(p, 'Live'), /"Points","Rank"/)
  assert.doesNotMatch(textReport(p, 'Live'), /%/)
  p.rules = { kind: 'rating' }
  p.total = 13
  assert.match(summary(p), /1.5 \/ 5/)
})

test('Only closed polls receive final headings', () => {
  assert.equal(standing({ state: 'open' }), 'Live Standings')
  assert.equal(standing({ state: 'full', rules: { kind: 'ranking' } }), 'Live Rankings')
  assert.equal(standing({ state: 'open', rules: { kind: 'rating' } }), 'Live Ratings')
  for (const kind of ['rating', 'ranking', 'choice']) {
    assert.equal(standing({ state: 'closed', rules: { kind } }), 'Final Results')
  }
})

test('All template categories have examples', () => {
  const counts = ['choice', 'rating', 'ranking'].map(
    (kind) => templates.filter((t) => (t[2].kind || 'choice') === kind).length,
  )
  assert.deepEqual(counts, [8, 3, 3])
})
