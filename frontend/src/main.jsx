import { trackActivity, forgetActivity } from './activity'
import icon from './livepoll.svg'
import React, { useState, useEffect, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import {
  BrowserRouter,
  Routes,
  Route,
  Link,
  Navigate,
  useNavigate,
  useLocation,
} from 'react-router-dom'
import Status from './Status'
import { request } from './api'
import './style.css'
import { Share, Home, Composer, Dashboard, PollPage } from './Polls'
import './polls.css'
import './studio.css'
import './next.css'
import './release.css'
import './schedule.css'
import './join.css'
import { saveDraft } from './draft'

function Example({ interactive = false }) {
  const [choice, setChoice] = useState(null)
  const total = choice ? 9 : 8
  if (interactive)
    return (
      <aside className="demo">
        <h2>
          It’s a tie.
          <br />
          <em>You decide.</em>
        </h2>
        <figure>
          <figcaption>Try a sample · {total} votes</figcaption>
          <strong>Which workshop should we run?</strong>
          {['Build a robot', 'Train an AI'].map((label) => {
            const selected = choice === label
            const count = selected ? 5 : 4
            const percent = Math.round((count * 100) / total)
            return (
              <button
                key={label}
                type="button"
                className="option"
                aria-pressed={selected}
                style={{ '--pct': percent + '%' }}
                onClick={() => setChoice(label)}
              >
                <span>{label}</span>
                <span>
                  {count} · {percent}%
                </span>
              </button>
            )
          })}
          <div className="feedback">
            <span role="status">
              {choice ? choice + ' leads 5–4.' : 'Pick one to break the tie.'}
            </span>
            <button type="button" disabled={!choice} onClick={() => setChoice(null)}>
              Reset
            </button>
          </div>
        </figure>
        <small>Practice only. No vote is saved.</small>
      </aside>
    )
  return (
    <aside>
      <h2>
        Ask a question.
        <br />
        <em>See the room.</em>
      </h2>
      <figure>
        <figcaption>Example poll · 20 votes</figcaption>
        <strong>When should we meet?</strong>
        {[
          ['Morning', 55],
          ['Afternoon', 30],
          ['Evening', 15],
        ].map(([label, pct]) => (
          <div key={label} className="option" style={{ '--pct': pct + '%' }}>
            {label}
            <span>{pct}%</span>
          </div>
        ))}
      </figure>
    </aside>
  )
}

function Form({ signup, destination, expired }) {
  const navigate = useNavigate()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [show, setShow] = useState(false)
  async function submit(event) {
    event.preventDefault()
    if (busy) return
    const { email, password } = Object.fromEntries(new FormData(event.currentTarget))
    const n = Array.from(password).length
    if (n < 8 || n > 128) return setError('Use 8–128 characters for your password.')
    setBusy(true)
    setError('')
    try {
      await request(signup ? '/auth/signup' : '/auth/login', { email: email.trim(), password })
      navigate(destination, { replace: true })
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }
  return (
    <form onSubmit={submit}>
      <span className="eyebrow">Creator access</span>
      <h1>{signup ? 'Create an Account' : 'Welcome back'}</h1>
      {expired && (
        <p className="notice" role="status">
          Your session ended. Sign in again to continue.
        </p>
      )}
      <p>
        {signup
          ? 'Set up your creator profile with an email and password.'
          : 'Sign in to your creator account.'}
      </p>
      <label htmlFor="email">Email address</label>
      <input
        type="email"
        name="email"
        id="email"
        autoComplete="email"
        required
        maxLength={254}
        placeholder="you@example.com"
      />
      <label htmlFor="password">Password</label>
      <div className="field">
        <input
          type={show ? 'text' : 'password'}
          id="password"
          name="password"
          autoComplete={signup ? 'new-password' : 'current-password'}
          required
        />
        <button type="button" onClick={() => setShow(!show)}>
          {show ? 'Hide' : 'Show'}
        </button>
      </div>
      {signup && <small>8–128 characters. We recommend at least 15.</small>}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <button disabled={busy} className="primary">
        {busy ? 'Please wait…' : signup ? 'Create Account' : 'Sign In'}
      </button>
      <p className="linkline">
        {signup ? 'Already registered? ' : 'New to Live Poll? '}
        <Link state={{ destination, expired }} to={signup ? '/login' : '/signup'}>
          {signup ? 'Sign In' : 'Create Account'}
        </Link>
      </p>
    </form>
  )
}

// Only explicitly supported internal destinations survive reauthentication.
function safeDestination(raw) {
  if (typeof raw === 'string') {
    try {
      const url = new URL(raw, location.origin)
      if (
        url.origin === location.origin &&
        (['/create', '/status', '/my-polls'].includes(url.pathname) ||
          /^\/p\/[A-Za-z0-9_-]{22}(?:\/share)?$/.test(url.pathname))
      ) {
        return url.pathname + url.search + url.hash
      }
    } catch {
      /* use the creator landing page */
    }
  }
  return '/create'
}

function Access({ mode }) {
  const navigate = useNavigate()
  const route = useLocation()
  const destination = safeDestination(route.state?.destination)
  const [session, setSession] = useState(null)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [revision, setRevision] = useState(0)
  const dashboardStart = useRef(null)
  const publicPollPage = mode === 'poll' || mode === 'share'
  const protectedPage = mode === 'create' || mode === 'my-polls'
  const authPage = mode === 'login' || mode === 'signup'
  const statusPage = mode === 'status'

  useEffect(() => {
    if (busy || !session?.user?.id) return
    return trackActivity(session.user.id, session.idleMinutes, () => setRevision((v) => v + 1))
  }, [session?.user?.id, session?.idleMinutes, busy, revision])

  function signInAgain() {
    navigate('/login', {
      replace: true,
      state: { expired: true, destination: route.pathname + route.search + route.hash },
    })
  }

  useEffect(() => {
    let active = true
    let timer
    let seq = 0
    function accept(data) {
      clearTimeout(timer)
      setError('')
      setSession(data)
      if (data.user) timer = setTimeout(verify, Math.max(100, data.remainingMs + 50))
    }
    async function verify() {
      if (!active || busy) return
      dashboardStart.current = null
      const id = ++seq
      clearTimeout(timer)
      try {
        // This is always read-only, including on reload and tab focus.
        const data = await request(protectedPage ? '/creator' : '/auth/me')
        if (!active || id !== seq) return
        accept(data)
      } catch (err) {
        if (!active || id !== seq) return
        if (publicPollPage) {
          // Keep already displayed totals during a transient authentication outage.
          setError(err.message)
          setSession((prev) => prev || { user: null })
          timer = setTimeout(verify, 5000)
          return
        }
        setSession(null)
        if (err.status === 401) {
          navigate('/login', {
            replace: true,
            state: {
              expired: err.code === 'SESSION_EXPIRED',
              destination: route.pathname + route.search + route.hash,
            },
          })
        } else setError(err.message)
      }
    }
    function resume(event) {
      // A regular page load already started verification. Recheck on bfcache restore.
      if (event.type === 'pageshow' && !event.persisted) return
      if (!document.hidden) verify()
    }
    if (mode === 'my-polls' && !session && !busy && revision === 0) {
      // The first authenticated dashboard frame supplies the initial session.
      // Keep the normal verification path for blocked streams and later checks.
      dashboardStart.current = (initial) => {
        dashboardStart.current = null
        if (initial?.user?.id) accept(initial)
        else verify()
      }
      timer = setTimeout(verify, 5000)
    } else verify()
    document.addEventListener('visibilitychange', resume)
    window.addEventListener('pageshow', resume)
    return () => {
      active = false
      dashboardStart.current = null
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', resume)
      window.removeEventListener('pageshow', resume)
    }
  }, [mode, route.key, busy, revision])

  async function act(logout) {
    if (busy) return
    setBusy(true)
    setNotice('')
    try {
      if (logout) {
        await request('/auth/logout', {})
        forgetActivity()
        saveDraft(session.user.id, null)
        navigate(publicPollPage ? route.pathname : '/login', { replace: true })
      } else {
        await request('/auth/activity', {})
        setNotice('Activity confirmed. Your original seven-day limit still applies.')
      }
    } catch (err) {
      if (err.status === 401) signInAgain()
      else setNotice(err.message)
    } finally {
      setBusy(false)
    }
  }

  const logout = session?.user && !error && (
    <button
      type="button"
      className="logout"
      data-session-action
      disabled={busy}
      onClick={() => act(true)}
    >
      Log Out
    </button>
  )
  if (statusPage)
    return (
      <>
        <div className="statusActions">
          {logout}
          {notice && <p role="alert">{notice}</p>}
          {session?.expired && (
            <Link
              to="/login"
              state={{ expired: true, destination: route.pathname + route.search + route.hash }}
            >
              Session ended. Sign in again
            </Link>
          )}
        </div>
        <Status />
      </>
    )
  if (session?.user && authPage) return <Navigate replace to={destination} />
  return (
    <div className="shell">
      <nav>
        <Link className="brand" to="/">
          <img src={icon} alt="" width="36" height="36" />
          Live Poll
        </Link>
        <div className="actions">
          {session?.user && !error && mode !== 'my-polls' && <Link to="/my-polls">My Polls</Link>}
          {session?.user && !error && mode === 'poll' && <Link to="/create">New Poll</Link>}
          {!session?.user && !authPage && mode !== 'my-polls' && (
            <Link to="/login" state={{ destination: publicPollPage ? route.pathname : '/create' }}>
              Sign In
            </Link>
          )}
          {logout}
        </div>
      </nav>
      {notice && <p role="status">{notice}</p>}
      {error && !publicPollPage ? (
        <>
          <p role="alert">{error}</p>
          <button className="logout" onClick={() => setRevision((v) => v + 1)}>
            Try Again
          </button>
        </>
      ) : mode === 'my-polls' ? (
        <Dashboard userId={session?.user?.id} start={dashboardStart} onExpired={signInAgain} />
      ) : !session ? (
        <p role="status">Checking your session…</p>
      ) : authPage ? (
        <main className="access">
          <Example />
          <section className="panel">
            <Form
              signup={mode === 'signup'}
              destination={destination}
              expired={mode === 'login' && (route.state?.expired || session.expired)}
            />
          </section>
        </main>
      ) : mode === 'home' ? (
        <Home Example={Example} />
      ) : mode === 'share' ? (
        <Share key={route.pathname + session.user?.id} />
      ) : mode === 'create' ? (
        <Composer userId={session.user.id} key={session.user.id} onExpired={signInAgain} />
      ) : (
        <PollPage
          key={route.pathname + session.user?.id}
          signedIn={!!session.user && !error}
          onExpired={signInAgain}
        />
      )}
      <footer className="bottom">
        <Link to="/status">Service Status</Link>
        {session?.user && (
          <button type="button" data-session-action disabled={busy} onClick={() => act(false)}>
            Stay Signed In
          </button>
        )}
      </footer>
    </div>
  )
}

createRoot(document.getElementById('root')).render(
  <BrowserRouter>
    <Routes>
      <Route path="/" element={<Access mode="home" />} />
      <Route path="/p/:id/share" element={<Access mode="share" />} />
      <Route path="/p/:id" element={<Access mode="poll" />} />
      {['login', 'signup', 'create', 'status', 'my-polls'].map((mode) => (
        <Route key={mode} path={'/' + mode} element={<Access key={mode} mode={mode} />} />
      ))}
      <Route path="*" element={<Navigate replace to="/" />} />
    </Routes>
  </BrowserRouter>,
)
