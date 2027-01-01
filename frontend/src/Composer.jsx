import { Schedule } from './Schedule'
import { normalize, saveDraft, loadDraft, scheduleFields } from './draft'
import React, { useState, useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import { request } from './api'
import { blank, days, formats, types, templates, paste, stars } from './formats'

function Picker({ draft, change, apply, busy, examples, show, group, choose }) {
  const choices = [
    ['choice', '◉', 'Pick one answer or several. Includes dates and times.'],
    ['ranking', '⇅', 'Order all the choices by preference.'],
    ['rating', '★', 'Collect feedback on a five-star scale.'],
  ]
  return (
    <section id="picker" className="paper starters">
      <div className="tabs">
        {['Poll Types', 'Templates'].map((s, i) => (
          <button
            type="button"
            key={s}
            aria-pressed={examples === !!i}
            onClick={() => {
              show(!!i)
              choose('')
            }}
          >
            {s}
          </button>
        ))}
      </div>
      {examples ? (
        group ? (
          <div className="examples" key={group}>
            <button type="button" className="add" onClick={() => choose('')}>
              ← All Templates
            </button>
            <h3>{types[group]}</h3>
            {templates
              .filter((t) => (t[2].kind || 'choice') === group)
              .map(([title, question, preset]) => (
                <button
                  key={title}
                  type="button"
                  className="pick"
                  disabled={busy}
                  aria-pressed={draft.template === title}
                  onClick={() => {
                    apply(
                      {
                        ...blank(),
                        question,
                        ...preset,
                        schedule: draft.schedule,
                        template: title,
                      },
                      'Template applied',
                    )
                    if (matchMedia('(max-width:900px)').matches)
                      document.getElementById('q').scrollIntoView({ block: 'center' })
                  }}
                >
                  <b>
                    {draft.template === title ? '✓ ' : ''}
                    {title}
                  </b>
                  <small>{question || 'Yes / No · Add your own question'}</small>
                </button>
              ))}
          </div>
        ) : (
          choices.map(([k, icon]) => (
            <button key={k} type="button" className="pick category81" onClick={() => choose(k)}>
              <span aria-hidden="true">{icon}</span>
              <div>
                <b>{types[k]}</b>
                <small>
                  Explore {templates.filter((t) => (t[2].kind || 'choice') === k).length} templates
                </small>
              </div>
              <strong>→</strong>
            </button>
          ))
        )
      ) : (
        choices.map(([kind, icon, hint]) => (
          <button
            type="button"
            key={kind}
            disabled={busy}
            className="pick type"
            aria-pressed={draft.kind === kind}
            onClick={() => change(kind)}
          >
            <span aria-hidden="true">{icon}</span>
            <div>
              <b>{types[kind]}</b>
              <small>{hint}</small>
            </div>
          </button>
        ))
      )}
    </section>
  )
}
export default function Composer({ onExpired, userId }) {
  const [restored] = useState(() => loadDraft(userId))
  const [note, notice] = useState(restored ? 'Draft restored from this browser' : '')
  const [d, update] = useState(restored || blank()),
    [undo, remember] = useState(null),
    [busy, wait] = useState(false),
    [error, setError] = useState(null),
    [examples, show] = useState(false),
    [group, choose] = useState('')
  const navigate = useNavigate(),
    lock = useRef(false)
  const { kind, format, options, multi, min, max, question, description, low, high, bulk, lines } =
    d
  const n = options.length,
    limit = max || n
  function fail(message) {
    setError(message ? { message } : null)
  }
  React.useEffect(() => {
    if (!error) return
    const timer = setTimeout(() => setError(null), 5000)
    return () => clearTimeout(timer)
  }, [error])
  function set(next, clear = false) {
    const draft = normalize(next)
    update(draft)
    notice(
      saveDraft(userId, clear ? null : draft)
        ? clear
          ? ''
          : 'Draft saved on this browser'
        : 'Draft storage unavailable on this browser',
    )
  }
  function patch(fields) {
    set({ ...d, ...fields })
    fail('')
    remember(null)
  }
  function apply(next, message, clear = false) {
    remember({ d, message })
    set(next, clear)
    fail('')
  }
  function change(next) {
    if (next === kind) return
    const keep = format === 'text'
    apply(
      {
        ...d,
        kind: next,
        template: null,
        format: 'text',
        options: keep ? options : ['', ''],
        bulk: false,
        lines: '',
        multi: false,
        min: 1,
        max: 0,
      },
      'Type changed',
    )
  }
  function changeFormat(f) {
    apply(
      {
        ...d,
        format: f,
        template: null,
        options: f === 'weekday' ? days.slice(0, 5) : ['', ''],
        min: 1,
        max: 0,
        bulk: false,
        lines: '',
      },
      'Format changed',
    )
  }
  function insert(append) {
    try {
      apply(
        { ...d, options: paste(options, lines, append), bulk: false, lines: '' },
        'Options updated',
      )
      requestAnimationFrame(() =>
        document.getElementById('choice0')?.scrollIntoView({ block: 'nearest' }),
      )
    } catch (e) {
      fail(e.message)
    }
  }
  const invalid = multi && (min > limit || limit > n || limit < 2)
  async function submit(e) {
    e.preventDefault()
    if (lock.current || bulk || invalid) return
    lock.current = true
    wait(true)
    fail('')
    const rules = {
      kind,
      format,
      min: multi ? min : 1,
      max: multi ? limit : 1,
      low: kind === 'rating' ? low : '',
      high: kind === 'rating' ? high : '',
    }
    try {
      const { poll } = await request('/polls', {
        question,
        description,
        options: kind === 'rating' ? stars : options,
        rules,
        ...scheduleFields(d.schedule),
      })
      saveDraft(userId, null)
      navigate('/p/' + poll.id + '/share', { replace: true })
    } catch (e) {
      if (e.status === 401) onExpired()
      else fail(e.message)
      lock.current = false
      wait(false)
    }
  }
  return (
    <main className="work studio">
      {error && (
        <div className="toast92" role="alert">
          {error.message}
          <button type="button" aria-label="Dismiss error" onClick={() => fail('')}>
            ×
          </button>
        </div>
      )}
      <div className="headline">
        <div>
          <span className="eyebrow">{types[kind]}</span>
          <h1>Create a Poll</h1>
          <div className="helper81">
            Not sure where to start?{' '}
            <button
              className="add"
              onClick={() => {
                show(true)
                choose('')
                const el = document.getElementById('picker')
                el.scrollIntoView({ block: 'nearest' })
                el.querySelector('.tabs button:last-child').focus({ preventScroll: true })
                if (!matchMedia('(prefers-reduced-motion: reduce)').matches)
                  el.animate([{ boxShadow: '0 0 0 4px #9787ee' }, { boxShadow: 'none' }], {
                    duration: 850,
                  })
              }}
            >
              Explore Templates →
            </button>
          </div>
        </div>
        <button
          className="btn"
          disabled={busy}
          onClick={() => {
            apply(
              { ...blank(), kind, format, options: format === 'weekday' ? [] : ['', ''] },
              'Form cleared',
              true,
            )
          }}
        >
          Clear Form
        </button>
      </div>
      <div className="columns compose">
        <form className="paper draft" onSubmit={submit}>
          <fieldset disabled={busy}>
            {note && (
              <small className="draft82" role="status">
                {note}
              </small>
            )}
            {undo && (
              <div className="undo" role="status">
                {undo.message}{' '}
                <button
                  className="add"
                  type="button"
                  onClick={() => {
                    set(undo.d)
                    remember(null)
                    fail('')
                  }}
                >
                  Undo
                </button>
              </div>
            )}
            <div className="line">
              <label htmlFor="q">Question</label>
              <small>{[...question].length} / 200</small>
            </div>
            <input
              id="q"
              required
              value={question}
              onChange={(e) => patch({ question: e.target.value })}
              placeholder="What would you like to ask?"
            />
            <div className="line">
              <label htmlFor="desc">
                Description <small>Optional</small>
              </label>
              <small>{[...description].length} / 500</small>
            </div>
            <textarea
              id="desc"
              rows="2"
              value={description}
              onChange={(e) => patch({ description: e.target.value })}
              placeholder="Add context for your group"
            />
            {kind === 'rating' ? (
              <>
                <div className="starPreview">☆ ☆ ☆ ☆ ☆</div>
                <div className="flex8">
                  {['low', 'high'].map((key, i) => (
                    <label key={key}>
                      {i ? 'High' : 'Low'} score label
                      <input
                        maxLength={32}
                        value={d[key]}
                        placeholder={i ? '5 stars' : '1 star'}
                        onChange={(e) => patch({ [key]: e.target.value })}
                      />
                    </label>
                  ))}
                </div>
              </>
            ) : (
              <>
                {kind === 'choice' && (
                  <label className="format">
                    Option Format
                    <select value={format} onChange={(e) => changeFormat(e.target.value)}>
                      {Object.entries(formats).map(([k, v]) => (
                        <option key={k} value={k}>
                          {v}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <div className="line options82">
                  <strong>Options</strong>
                  <button
                    type="button"
                    className="add"
                    disabled={!options.some(Boolean) && !lines && n <= 2}
                    onClick={() => {
                      apply(
                        {
                          ...d,
                          options: format === 'weekday' ? [] : ['', ''],
                          lines: '',
                          bulk: false,
                          min: 1,
                          max: 0,
                        },
                        'Options cleared',
                      )
                      requestAnimationFrame(() => document.getElementById('choice0')?.focus())
                    }}
                  >
                    Clear Options
                  </button>
                  {format === 'text' && (
                    <button className="add" type="button" onClick={() => patch({ bulk: !bulk })}>
                      {bulk ? 'Cancel Paste' : 'Paste List'}
                    </button>
                  )}
                  <small>
                    {n} / {format === 'weekday' ? 7 : 10}
                  </small>
                </div>
                {bulk && (
                  <div className="bulk">
                    <label>
                      One option per line
                      <textarea
                        autoFocus
                        rows={4}
                        value={lines}
                        onChange={(e) => patch({ lines: e.target.value })}
                      />
                    </label>
                    <button type="button" className="btn solid" onClick={() => insert(true)}>
                      Add to Existing
                    </button>{' '}
                    <button type="button" className="btn" onClick={() => insert(false)}>
                      Replace All
                    </button>
                  </div>
                )}
                {format.includes('time') && <p>All times in IST (UTC+05:30)</p>}
                {format === 'weekday' ? (
                  <>
                    <div className="week">
                      {days.map((day) => (
                        <button
                          type="button"
                          key={day}
                          aria-label={day}
                          aria-pressed={options.includes(day)}
                          onClick={() =>
                            patch({
                              options: days.filter((x) => options.includes(x) !== (day === x)),
                            })
                          }
                        >
                          {day.slice(0, 3)}
                        </button>
                      ))}
                    </div>
                    {['Weekdays', 'Weekend', 'All Days'].map((title, i) => (
                      <button
                        type="button"
                        className="add"
                        key={title}
                        onClick={() =>
                          patch({ options: [days.slice(0, 5), days.slice(5), days][i] })
                        }
                      >
                        {title}
                      </button>
                    ))}
                    {n < 2 && <p role="alert">Choose at least two days.</p>}
                  </>
                ) : (
                  <>
                    {options.map((v, i) => (
                      <div className="choice" key={format + i}>
                        <span>{String.fromCharCode(65 + i)}</span>
                        <input
                          type={format}
                          required
                          id={'choice' + i}
                          aria-label={'Option ' + (i + 1)}
                          value={v}
                          placeholder={'Option ' + (i + 1)}
                          onChange={(e) =>
                            patch({
                              options: options.map((x, j) => (i === j ? e.target.value : x)),
                            })
                          }
                        />
                        {(n > 2 || !!v) && (
                          <button
                            type="button"
                            className="remove"
                            aria-label={(n > 2 ? 'Remove option ' : 'Clear option ') + (i + 1)}
                            onClick={() => {
                              patch({
                                options:
                                  n > 2
                                    ? options.filter((_, j) => j !== i)
                                    : options.map((x, j) => (j === i ? '' : x)),
                              })
                              if (n === 2) document.getElementById('choice' + i)?.focus()
                            }}
                          >
                            ×
                          </button>
                        )}
                      </div>
                    ))}
                    {n < 10 && (
                      <button
                        type="button"
                        className="add"
                        onClick={() => {
                          patch({ options: [...options, ''] })
                          requestAnimationFrame(() =>
                            document.getElementById('choice' + n)?.focus(),
                          )
                        }}
                      >
                        ＋ Add Option
                      </button>
                    )}
                  </>
                )}
                {kind === 'choice' ? (
                  <>
                    <label className="multi">
                      <input
                        type="checkbox"
                        checked={multi}
                        onChange={(e) => patch({ multi: e.target.checked, min: 1, max: 0 })}
                      />
                      Allow multiple selections
                    </label>
                    {multi && n >= 2 && (
                      <div className="flex8">
                        {['min', 'max'].map((key, i) => (
                          <label key={key}>
                            {i ? 'Maximum' : 'Minimum'} selections
                            <select
                              value={d[key]}
                              onChange={(e) => patch({ [key]: Number(e.target.value) })}
                            >
                              {i === 1 && <option value={0}>All options</option>}
                              {d[key] > n && (
                                <option disabled value={d[key]}>
                                  {d[key]} (adjust)
                                </option>
                              )}
                              {options.map(
                                (_, j) =>
                                  j >= i && (
                                    <option key={j} value={j + 1}>
                                      {j + 1}
                                    </option>
                                  ),
                              )}
                            </select>
                          </label>
                        ))}
                      </div>
                    )}
                    {invalid && n >= 2 && (
                      <p role="alert">Adjust selection limits to match the available options.</p>
                    )}
                  </>
                ) : (
                  <p>Voters rank every choice. First place earns {n} points, last place earns 1.</p>
                )}
              </>
            )}
            <Schedule value={d.schedule} change={(schedule) => patch({ schedule })} />

            <button className="btn solid wide" disabled={busy || bulk || invalid || n < 2}>
              {busy ? 'Creating…' : 'Create Poll and Get Link'}
            </button>
          </fieldset>
        </form>
        <Picker
          examples={examples}
          show={show}
          group={group}
          choose={choose}
          draft={d}
          change={change}
          apply={apply}
          busy={busy}
        />
      </div>
    </main>
  )
}
