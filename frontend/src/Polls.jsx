import { Join, ShareCode } from './Join'
import Results from './Results'
import MyPolls from './Dashboard'
import Explorer from './Explorer'
import { standing } from './formats'
import { instruction, types } from './formats'
export { default as Composer } from './Composer'
import { QRCodeCanvas } from 'qrcode.react'
import { mergeReceipt, useLivePoll } from './useLivePoll'
import { Deadline } from './Schedule'
import React, { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import Ballot, { openPoll } from './Ballot'
import { request } from './api'

const validID = /^[A-Za-z0-9_-]{22}$/

export function Home({ Example }) {
  return (
    <main>
      <div className="access">
        <Example interactive />
        <section className="panel">
          <span className="eyebrow">Live Poll</span>
          <h1>What does everyone think?</h1>
          <p>
            Share a question with your group. Join with a code or link. No account needed to vote.
          </p>
          <Link className="btn solid wide" to="/create">
            Create a Poll
          </Link>
          <Join />
        </section>
      </div>
      <Explorer />
    </main>
  )
}

function Copy({ url, show = false }) {
  const [state, setState] = useState('')
  const field = useRef(null)
  useEffect(() => {
    if (state === 'fallback') field.current?.select()
    if (state === 'copied') {
      const t = setTimeout(() => setState(''), 2500)
      return () => clearTimeout(t)
    }
  }, [state])
  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
      setState('copied')
    } catch {
      setState('fallback')
    }
  }
  return (
    <div className="copy">
      {(show || state === 'fallback') && (
        <input
          aria-label="Poll link"
          ref={field}
          value={url}
          readOnly
          onFocus={(e) => e.target.select()}
        />
      )}
      <button
        type="button"
        className={'btn ' + (show ? 'solid' : '')}
        onClick={copy}
        aria-live="polite"
      >
        {state === 'copied' ? 'Copied!' : 'Copy Link'}
      </button>
      {state === 'fallback' && <small role="status">Select and copy the link manually.</small>}
    </div>
  )
}

function State({ poll }) {
  return (
    <span className={'pill ' + poll.state}>
      {poll.state === 'open' ? 'Open' : poll.state === 'closed' ? 'Closed' : 'Full'}
    </span>
  )
}

export function Dashboard(props) {
  return <MyPolls {...props} Copy={Copy} State={State} />
}
export function PollPage({ signedIn, onExpired }) {
  const { id } = useParams()
  const [data, setData] = useState(null)
  const [error, setError] = useState('')
  const [voting, setVoting] = useState(false)
  const [closing, setClosing] = useState(false)
  const status = useLivePoll(data && data.poll.state !== 'closed' ? id : null, setData)
  const dialog = useRef(null)
  useEffect(() => {
    let active = true
    if (!validID.test(id)) {
      setError('That poll link is invalid.')
      return
    }
    openPoll(id)
      .then((d) => {
        if (active) setData(mergeReceipt(null, d))
      })
      .catch((e) => {
        if (active) setError(e.message)
      })
    return () => {
      active = false
    }
  }, [id])
  async function close() {
    if (closing) return
    setClosing(true)
    setError('')
    try {
      const result = await request('/polls/' + id + '/close', {})
      setData((prev) => mergeReceipt(prev, result))
    } catch (err) {
      if (err.status === 401) onExpired()
      else setError(err.message)
    } finally {
      setClosing(false)
      dialog.current?.close()
    }
  }
  if (!data)
    return (
      <main className="work">
        <p role={error ? 'alert' : 'status'}>{error || 'Opening poll…'}</p>
        <Link to="/">Back Home</Link>
      </main>
    )
  const { poll: p } = data
  const owner = signedIn && data.isOwner
  return (
    <main className="work studio">
      <div className="columns">
        <div>
          <section className="paper question">
            <div className="meta">
              <State poll={p} />
              {p.total} {p.total === 1 ? 'response' : 'responses'}
              {owner && ' · Your poll'}
              {p.state !== 'closed' && (
                <span role="status" className="connection" data-state={status}>
                  {status}
                </span>
              )}
            </div>
            <h1>{p.question}</h1>
            <Deadline poll={p} live />
            {p.description && <p className="description">{p.description}</p>}
            {p.state !== 'closed' && status === 'Delayed' && (
              <p className="hint">Results refresh about every 15 seconds.</p>
            )}
            {p.state !== 'closed' && ['Reconnecting', 'Results unavailable'].includes(status) && (
              <p className="hint">Showing the last known results. Trying to reconnect…</p>
            )}
            <a className="browse" href="#results">
              View {standing(p)} ↓
            </a>
            <Ballot
              key={data.revision || 'new'}
              data={data}
              update={setData}
              busy={voting}
              setBusy={setVoting}
              unavailable={status === 'Results unavailable' || status === 'Reconnecting'}
            />
            <Link className="btn wide" to={'/p/' + p.id + '/share'}>
              {owner
                ? 'Share Link & QR Code'
                : p.state === 'open'
                  ? 'Invite Friends'
                  : 'Share Results'}
            </Link>
            {error && <p role="alert">{error}</p>}
          </section>
          <div className="headline">
            <Link to={owner ? '/my-polls' : '/create'}>
              {owner ? '← My Polls' : 'Create Your Own Poll'}
            </Link>
            {owner && p.state !== 'closed' && (
              <button
                className="btn danger"
                disabled={voting}
                onClick={() => dialog.current.showModal()}
              >
                Close Poll
              </button>
            )}
          </div>
        </div>
        <Results poll={p} owner={owner} status={status} />
      </div>
      {owner && p.state !== 'closed' && (
        <dialog
          ref={dialog}
          aria-labelledby="confirm"
          onCancel={(e) => {
            if (closing) e.preventDefault()
          }}
        >
          <h2 id="confirm">Close this poll?</h2>
          <p>This permanently ends voting. The link will still show final results.</p>
          <div className="actions">
            <button className="btn" disabled={closing} onClick={() => dialog.current.close()}>
              Cancel
            </button>
            <button className="btn danger" disabled={closing} onClick={close}>
              {closing ? 'Closing…' : 'Close Permanently'}
            </button>
          </div>
        </dialog>
      )}
    </main>
  )
}

export function Share() {
  const { id } = useParams()
  const [{ poll, isOwner }, set] = useState({}),
    [error, fail] = useState('')
  const qr = useRef(null)
  const path = '/p/' + id,
    url = location.origin + path
  useEffect(() => {
    let alive = true
    if (!validID.test(id)) {
      fail('Invalid poll link.')
      return
    }
    request('/polls/' + id + '/share')
      .then((data) => {
        if (!alive) return
        set(data)
      })
      .catch((e) => alive && fail(e.message))
    return () => {
      alive = false
    }
  }, [id])
  function download() {
    const a = document.createElement('a')
    a.href = qr.current.toDataURL('image/png')
    a.download = 'poll-' + id + '-qr.png'
    a.click()
  }
  if (!poll)
    return (
      <main className="work">
        <p role="status">{error || 'Loading poll…'}</p>
        {error && <Link to="/">Back to Home</Link>}
      </main>
    )
  return (
    <main className="work studio">
      <div className="headline">
        <h1>
          {poll.state !== 'open'
            ? 'Share Results'
            : isOwner
              ? 'Your Poll Is Ready!'
              : 'Invite Friends'}
        </h1>
      </div>
      <div className="columns">
        <section className="paper share8">
          <span className="eyebrow">Scan to Open</span>
          <QRCodeCanvas
            ref={qr}
            value={url}
            level="M"
            marginSize={4}
            size={768}
            style={{ width: 'min(100%, 224px)', height: 'auto' }}
            title="Scan to Open the public poll"
          />
          <button className="add" onClick={download}>
            Download QR
          </button>
          <ShareCode id={id} />
          <Copy url={url} show />
          <p>
            {['localhost', '127.0.0.1'].includes(location.hostname)
              ? 'Local preview · QR and link work on this computer only.'
              : 'Anyone with the link or code can open this poll without signing in.'}
          </p>
          <Link className="btn solid wide" to={path}>
            {poll.state === 'closed'
              ? 'View Final Results'
              : isOwner
                ? 'View Live Poll'
                : 'Back to Poll'}{' '}
            →
          </Link>
          <Link className="btn wide" to="/create">
            {isOwner ? 'Create Another Poll' : 'Create Your Own Poll'}
          </Link>
        </section>
        <section className="paper">
          <span className="eyebrow">Poll Preview · {types[poll.rules?.kind] || types.choice}</span>
          <h2>{poll.question}</h2>
          <Deadline poll={poll} />
          <p>{poll.description}</p>
          <small>{instruction(poll)}</small>
          {poll.rules?.kind === 'rating' ? (
            <>
              <div className="starPreview">☆ ☆ ☆ ☆ ☆</div>
              <div className="line">
                <span>{poll.rules.low || '1 star'}</span>
                <span>{poll.rules.high || '5 stars'}</span>
              </div>
            </>
          ) : (
            poll.options.map((o) => (
              <p className="preview8" key={o.id}>
                {o.label}
              </p>
            ))
          )}
        </section>
      </div>
    </main>
  )
}
