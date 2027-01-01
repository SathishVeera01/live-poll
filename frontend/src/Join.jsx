import React, { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { request } from './api'

export function Join() {
  const navigate = useNavigate()
  const [error, fail] = useState('')
  const [busy, wait] = useState(false)
  async function join(e) {
    e.preventDefault()
    if (busy) return
    const raw = new FormData(e.currentTarget).get('link').trim()
    const code = raw.toUpperCase().replace(/[ -]/g, '')
    fail('')
    if (/^[A-HJ-NP-Z2-9]{8}$/.test(code)) {
      wait(true)
      try {
        const { id } = await request('/join', { code })
        navigate('/p/' + id)
      } catch (e) {
        fail(e.message)
        wait(false)
      }
      return
    }
    try {
      const u = new URL(raw)
      if (
        u.origin !== location.origin ||
        u.username ||
        u.password ||
        !/^\/p\/[A-Za-z0-9_-]{22}\/?$/.test(u.pathname)
      )
        throw Error()
      navigate(u.pathname.replace(/\/$/, ''))
    } catch {
      fail('Enter an 8-character code or paste a poll link from this site.')
    }
  }
  return (
    <form className="join92" onSubmit={join}>
      <label htmlFor="link">Join a Poll</label>
      <div>
        <input
          id="link"
          name="link"
          type="text"
          aria-label="Poll code or link"
          autoComplete="off"
          spellCheck={false}
          disabled={busy}
          required
          maxLength={2048}
          onChange={() => fail('')}
          placeholder="Enter code or paste link"
        />
        <button className="btn solid" disabled={busy}>
          {busy ? 'Joining…' : 'Join →'}
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
    </form>
  )
}

export function ShareCode({ id }) {
  const [code, set] = useState('')
  const [failed, fail] = useState(false)
  const [retry, again] = useState(0)
  const [notice, say] = useState('')
  useEffect(() => {
    let alive = true
    request('/polls/' + id + '/code', {})
      .then((data) => {
        if (alive) set(data.code)
      })
      .catch(() => {
        if (alive) fail(true)
      })
    return () => {
      alive = false
    }
  }, [id, retry])
  useEffect(() => {
    if (notice) {
      const t = setTimeout(() => say(''), 2600)
      return () => clearTimeout(t)
    }
  }, [notice])
  async function copy() {
    try {
      await navigator.clipboard.writeText(code)
      say('Copied!')
    } catch {
      say('Select the code to copy it.')
    }
  }
  return (
    <div className="code92">
      <span>Join code</span>
      {failed ? (
        <button
          className="add"
          onClick={() => {
            fail(false)
            again(retry + 1)
          }}
        >
          Retry code
        </button>
      ) : code ? (
        <>
          <strong>
            {code.slice(0, 4)} {code.slice(4)}
          </strong>
          <button type="button" className="add" onClick={copy}>
            {notice === 'Copied!' ? notice : 'Copy Code'}
          </button>
        </>
      ) : (
        <span>Loading…</span>
      )}
      <small role="status">
        {notice && notice !== 'Copied!' ? notice : 'Enter on ' + location.host}
      </small>
    </div>
  )
}
