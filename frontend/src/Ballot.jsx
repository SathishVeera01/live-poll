import { Ranking, Rating } from './Inputs'
import { instruction } from './formats'
import { mergeReceipt, notifyTabs } from './useLivePoll'
import React, { useRef, useState } from 'react'
import { request } from './api'

// Serialize first visits across tabs where Web Locks are supported. Confirm
// that the HttpOnly cookie actually came back before enabling submission.
export function openPoll(id) {
  const load = async () => {
    const path = '/polls/' + id
    const first = await request(path)
    return first.voterReady || first.poll.state === 'closed' ? first : request(path)
  }
  return navigator.locks ? navigator.locks.request('poll-voter-init', load) : load()
}

export default function Ballot({ data, update, busy, setBusy, unavailable }) {
  const { poll, myChoice, voterReady } = data
  const [selection, select] = useState('')
  const [error, setError] = useState('')
  const [uncertain, pause] = useState(false)
  const lock = useRef(false)
  const { kind, min = 1, max = 1 } = poll.rules || {}
  const rank = kind === 'ranking',
    rating = kind === 'rating',
    multi = max > 1
  const chosen = myChoice && {
    label: [...myChoice]
      .map((id) => poll.options.find((o) => o.id === id)?.label)
      .join(rank ? ' → ' : ', '),
  }
  const valid = rank
    ? selection.length === poll.options.length
    : selection.length >= (min || 1) && selection.length <= (max || 1)
  const noun = rank ? 'Ranking' : rating ? 'Rating' : 'Vote'
  const [mode, setMode] = useState('view')
  const [notice, setNotice] = useState('')
  const editable = !unavailable && poll.state !== 'closed' && voterReady && !uncertain
  const canVote = editable && (chosen ? mode === 'change' : poll.state === 'open')
  const withdrawing = editable && chosen && mode === 'withdraw'
  function switchMode(next) {
    select(next === 'change' ? myChoice : '')
    setMode(next)
    setError('')
    setNotice('')
  }
  async function submit(e) {
    e.preventDefault()
    if (busy || lock.current || (!withdrawing && (!canVote || !valid || selection === myChoice)))
      return
    lock.current = true
    setBusy(true)
    setError('')
    setNotice('')
    const path = '/polls/' + poll.id
    const action = chosen ? '/' + mode : ''
    const body = chosen ? { previous: myChoice, revision: data.revision } : {}
    if (!withdrawing) body.optionId = selection
    try {
      const result = await request(path + '/votes' + action, body)
      update((prev) => mergeReceipt(prev, result))
      notifyTabs(poll.id)
      if (withdrawing) setNotice('Vote withdrawn. You can vote again while a place is available.')
    } catch (err) {
      // Never replay a failed edit automatically. Another tab may have acted.
      try {
        const latest = await request(path)
        update((prev) => mergeReceipt(prev, latest))
        const uncertainWrite = !err.status || err.status >= 500
        pause(uncertainWrite || !latest.voterReady)
        setError(
          uncertainWrite ? 'Update unconfirmed. Reload to check the latest results.' : err.message,
        )
      } catch {
        pause(true)
        setError('Results may be outdated. Reload to check your vote.')
      }
    } finally {
      select('')
      setMode('view')
      lock.current = false
      setBusy(false)
    }
  }
  return (
    <form className="ballot" onSubmit={submit}>
      <fieldset disabled={busy}>
        <legend>
          {canVote
            ? instruction(poll) + ' · No account needed'
            : rank
              ? 'Your ballot'
              : rating
                ? poll.state === 'closed'
                  ? 'Final Results'
                  : 'Live Ratings'
                : poll.state === 'closed'
                  ? 'Final Results'
                  : 'Current Standings'}
        </legend>
        {canVote && multi && (
          <p role="status">
            {selection.length} of {max} selected
            {selection.length === max ? ' · Deselect one to change your choices.' : ''}
          </p>
        )}
        {rank ? (
          canVote && <Ranking {...{ poll, selection, select, busy }} />
        ) : rating && canVote ? (
          <Rating {...{ poll, selection, select }} />
        ) : (
          poll.options.map((o) => {
            const pct = poll.total ? Math.round((100 * o.count) / poll.total) : 0
            const active = (canVote ? selection : myChoice).includes(o.id)
            const Row = canVote ? 'label' : 'div'
            return (
              <Row
                key={o.id}
                className={'resultRow' + (active && (canVote || chosen) ? ' picked' : '')}
                style={{ '--share': pct + '%' }}
              >
                {canVote && (
                  <input
                    type={multi ? 'checkbox' : 'radio'}
                    disabled={multi && !active && selection.length >= max}
                    name="vote"
                    value={o.id}
                    aria-label={o.label}
                    checked={active}
                    onChange={() =>
                      select(
                        !multi
                          ? o.id
                          : active
                            ? selection.replace(o.id, '')
                            : [...selection, o.id].sort().join(''),
                      )
                    }
                  />
                )}
                <span>
                  {o.label}
                  {myChoice.includes(o.id) && <small> · Your vote</small>}
                </span>
                <b>
                  {o.count} · {pct}%
                </b>
              </Row>
            )
          })
        )}
      </fieldset>
      {canVote && (
        <button
          type="submit"
          className="btn solid wide"
          disabled={busy || !valid || selection === myChoice}
        >
          {busy ? 'Submitting…' : chosen ? 'Save Change' : 'Submit ' + noun}
        </button>
      )}
      {withdrawing && (
        <div className="hint">
          <p>
            Withdraw your {noun.toLowerCase()} for <strong>{chosen.label}</strong>? This frees your
            place.
          </p>
          <button type="submit" className="btn danger" disabled={busy}>
            Confirm Withdrawal
          </button>
        </div>
      )}
      <div role="status">
        {notice && <p className="receipt">{notice}</p>}
        {chosen && (
          <p className="receipt">
            ✓ Vote recorded for <strong>{chosen.label}</strong>.
          </p>
        )}
        {poll.state === 'closed' ? (
          <p className="hint">Voting has ended. These results are final.</p>
        ) : poll.state === 'full' ? (
          <p className="hint">This poll is full. Existing voters can still change or withdraw.</p>
        ) : !voterReady ? (
          <p className="hint">Allow cookies and reload this page to vote.</p>
        ) : null}
      </div>
      {chosen && editable && (
        <div className="ballotActions">
          {mode === 'view' ? (
            <>
              <button
                className="btn"
                type="button"
                disabled={busy}
                onClick={() => switchMode('change')}
              >
                Change {noun}
              </button>
              <button
                className="btn danger"
                type="button"
                disabled={busy}
                onClick={() => switchMode('withdraw')}
              >
                Withdraw {noun}
              </button>
            </>
          ) : (
            <button
              className="btn"
              type="button"
              disabled={busy}
              onClick={() => switchMode('view')}
            >
              Cancel
            </button>
          )}
        </div>
      )}
      {error && <p role="alert">{error}</p>}
      {uncertain && (
        <button className="btn" type="button" onClick={() => location.reload()}>
          Reload poll
        </button>
      )}
    </form>
  )
}
