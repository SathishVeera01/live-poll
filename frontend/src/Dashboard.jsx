import { Deadline } from './Schedule'
import React, { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { summary, colors, percent, place } from './report'

const labels = {
  single: 'Single Choice',
  multi: 'Multiple Selection',
  schedule: 'Date & Time',
  rating: 'Rating',
  ranking: 'Ranking',
}
function category({ rules: r }) {
  if (r?.kind === 'ranking' || r?.kind === 'rating') return r.kind
  if (r?.format && r.format !== 'text') return 'schedule'
  return r?.max > 1 ? 'multi' : 'single'
}
function Mini({ poll: p, type }) {
  const [expanded, toggle] = useState(false)
  if (!p.total) return <div className="mini" />
  if (type === 'single')
    return (
      <div className="mini">
        {p.options.map((o, i) => (
          <span
            key={o.id}
            title={o.label + ' · ' + o.count}
            style={{ width: (100 * o.count) / p.total + '%', background: colors[i] }}
          />
        ))}
      </div>
    )
  if (type === 'rating') {
    const avg = p.options.reduce((s, o, i) => s + o.count * (i + 1), 0) / p.total
    return (
      <span className="score81" aria-hidden="true" style={{ '--avg': avg * 20 + '%' }}>
        ★★★★★
      </span>
    )
  }
  const rank = type === 'ranking',
    list = [...p.options].sort((a, b) => b.count - a.count)
  return (
    <div className="breakdown">
      {list.slice(0, expanded ? 10 : 3).map((o) => (
        <div key={o.id}>
          <span>
            {rank && '#' + place(p, o) + ' · '}
            {o.label}
          </span>
          <i>
            <em
              style={{ width: (100 * o.count) / (rank ? p.total * list.length : p.total) + '%' }}
            />
          </i>
          <b>{rank ? o.count + ' pts' : percent(o.count, p.total) + '%'}</b>
        </div>
      ))}
      {list.length > 3 && (
        <button className="add" aria-expanded={expanded} onClick={() => toggle(!expanded)}>
          {expanded ? 'Show Less' : 'View All (' + list.length + ')'}
        </button>
      )}
    </div>
  )
}
const defaults = { q: '', type: '', state: '', sort: 'newest', page: 1 }
export default function Dashboard({ userId, start, onExpired, Copy, State }) {
  const [filter, set] = useState(defaults),
    [data, update] = useState(null),
    [status, mark] = useState('')
  const expire = useRef(onExpired)
  expire.current = onExpired
  const query = new URLSearchParams(filter).toString()
  function change(fields) {
    set({ ...filter, page: 1, ...fields })
  }
  useEffect(() => {
    let stream,
      stopped = false,
      timer,
      watch
    function offline() {
      stream?.close()
      clearTimeout(watch)
      clearTimeout(timer)
      mark('Reconnecting')
    }
    function connect() {
      if (stopped) return
      if (!navigator.onLine) return offline()
      stream?.close()
      const source = new EventSource('/api/me/dashboard?session=1&' + query)
      stream = source
      function arm() {
        clearTimeout(watch)
        watch = setTimeout(() => {
          offline()
          connect()
        }, 26000)
      }
      arm()
      source.onerror = () => {
        if (!stopped && source === stream) {
          offline()
          timer = setTimeout(connect, 2400)
        }
      }
      source.onmessage = (e) => {
        if (stopped || source !== stream) return
        arm()
        const next = JSON.parse(e.data)
        if (next.status === 'Expired') {
          offline()
          if (start.current) start.current(null)
          else expire.current()
          return
        }
        mark(next.status)
        if (!next.stats) return
        start.current?.(next.session)
        if (!next.items.length && filter.page > 1) {
          set((prev) => ({ ...prev, page: Math.max(1, Math.ceil(next.matches / 20)) }))
          return
        }
        update({ ...next, query })
      }
    }
    // Brief initial handshakes don't need a flashing badge. Never show Live
    // until a server frame confirms it. Real disconnects remain immediate.
    mark('')
    const pending = setTimeout(() => mark((prev) => prev || 'Connecting'), 250)
    if (filter.q) timer = setTimeout(connect, 230)
    else connect()
    window.addEventListener('offline', offline)
    window.addEventListener('online', connect)
    return () => {
      stopped = true
      clearTimeout(pending)
      clearTimeout(timer)
      clearTimeout(watch)
      stream?.close()
      window.removeEventListener('offline', offline)
      window.removeEventListener('online', connect)
    }
  }, [query, filter.page, filter.q])
  // Account changes in another tab must discard the previous query and cards.
  const mismatch = !!(userId && data?.session && userId !== data.session.user.id)
  useEffect(() => {
    if (mismatch) window.location.reload()
  }, [mismatch])
  const ready = !!userId && !mismatch
  const stats = ready ? data?.stats : null,
    current = ready && data?.query === query
  return (
    <main className="work library dash81">
      <div className="headline">
        <div>
          <span className="eyebrow">Creator Workspace</span>
          <h1>
            My Polls{' '}
            {status && (
              <span className="connection" role="status" data-state={status}>
                {status}
              </span>
            )}
          </h1>
        </div>
        {ready && (
          <Link className="btn solid" to="/create">
            ＋ New Poll
          </Link>
        )}
      </div>
      <div className="stats81">
        {[
          ['Total Polls', stats?.total],
          ['Open', stats && stats.total - stats.closed - stats.full],
          ['Closed', stats?.closed],
          ['Total Responses', stats?.responses],
        ].map(([name, value]) => (
          <div key={name}>
            <small>{name}</small>
            <b>{value ?? '—'}</b>
            {name === 'Total Polls' && stats?.full > 0 && <small>{stats.full} full</small>}
          </div>
        ))}
      </div>
      {ready && (
        <div className="filters81">
          <input
            type="search"
            placeholder="Search all polls…"
            aria-label="Search all polls"
            maxLength={200}
            value={filter.q}
            onChange={(e) => change({ q: e.target.value })}
          />
          {[
            ['type', 'Poll Type', { '': 'All Types', ...labels }],
            [
              'state',
              'Poll Status',
              { '': 'All Statuses', open: 'Open', closed: 'Closed', full: 'Full' },
            ],
            [
              'sort',
              'Sort By',
              {
                newest: 'Newest First',
                oldest: 'Oldest First',
                most: 'Most Responses',
                fewest: 'Fewest Responses',
              },
            ],
          ].map(([key, title, values]) => (
            <select
              key={key}
              aria-label={title}
              value={filter[key]}
              onChange={(e) => change({ [key]: e.target.value })}
            >
              {Object.entries(values).map(([v, s]) => (
                <option value={v} key={v}>
                  {s}
                </option>
              ))}
            </select>
          ))}
        </div>
      )}
      {current ? (
        <>
          <div className="line">
            <small>
              {data.matches} {data.matches === 1 ? 'poll' : 'polls'}
            </small>
            {query !== new URLSearchParams(defaults).toString() && (
              <button className="add" onClick={() => set(defaults)}>
                Reset Filters
              </button>
            )}
          </div>
          {!data.items.length && (
            <section className="paper">
              {stats.total
                ? 'No matching polls. Try another filter.'
                : 'Create your first poll to get started.'}
            </section>
          )}
          {data.items.map((p) => {
            const type = category(p)
            return (
              <article key={p.id} className="paper entry">
                <div>
                  <div className="meta">
                    <State poll={p} />
                    <span className={'tag81 ' + type}>{labels[type]}</span>
                    <time>
                      {new Date(p.createdAt).toLocaleString(undefined, {
                        dateStyle: 'medium',
                        timeStyle: 'short',
                      })}
                    </time>{' '}
                    · {p.total} {p.total === 1 ? 'response' : 'responses'}
                  </div>
                  <h2>
                    <Link to={'/p/' + p.id}>{p.question}</Link>
                  </h2>
                  <Deadline poll={p} />
                  <Mini poll={p} type={type} />
                  <small>{summary(p)}</small>
                </div>
                <div className="actions">
                  <Link className="btn" to={'/p/' + p.id + '/share'}>
                    Share
                  </Link>
                  <Copy url={location.origin + '/p/' + p.id} />
                  <Link className="btn" to={'/p/' + p.id}>
                    {p.state === 'closed' ? 'View Results' : 'View Poll'}
                  </Link>
                </div>
              </article>
            )
          })}
          {data.matches > 20 && (
            <div className="line">
              <button
                className="btn"
                disabled={filter.page === 1}
                onClick={() => change({ page: filter.page - 1 })}
              >
                Previous
              </button>
              Page {filter.page} of {Math.ceil(data.matches / 20)}
              <button
                className="btn"
                disabled={filter.page * 20 >= data.matches}
                onClick={() => change({ page: filter.page + 1 })}
              >
                Next
              </button>
            </div>
          )}
        </>
      ) : (
        <p role="status">{status === 'Reconnecting' ? 'Reconnecting…' : 'Loading polls…'}</p>
      )}
    </main>
  )
}
