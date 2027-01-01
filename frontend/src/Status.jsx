import React, { useEffect, useState } from 'react'

const messages = {
  checking: ['Checking services…', 'Waiting for the API and both databases.'],
  ok: ['All services ready', 'Go reached MongoDB and Redis. The poll indexes are ready.'],
  degraded: ['Redis unavailable', 'MongoDB is ready. Restart Redis and check again.'],
  unavailable: ['Storage unavailable', 'Start MongoDB and wait for Go to prepare the indexes.'],
  error: ['API unavailable', 'Start Go in the backend terminal, then try again.'],
}

export default function Status() {
  const [result, setResult] = useState({ status: 'checking' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const timeout = setTimeout(() => controller.abort(), 6000)
    let current = true
    async function checkAPI() {
      try {
        const response = await fetch('/api/health', {
          signal: controller.signal,
          cache: 'no-store',
        })
        // A 503 from our API contains useful details about unavailable storage.
        const data = await response.json()
        if (
          data.service !== 'poll-api' ||
          !['ok', 'degraded', 'unavailable'].includes(data.status) ||
          [data.mongodb, data.redis, data.indexes].some((value) => typeof value !== 'boolean')
        ) {
          throw new Error('Unexpected API response')
        }
        if (current) setResult(data)
      } catch {
        if (current) setResult({ status: 'error' })
      } finally {
        clearTimeout(timeout)
      }
    }
    checkAPI()
    return () => {
      current = false
      clearTimeout(timeout)
      controller.abort()
    }
  }, [attempt])

  const { status } = result
  const services = [
    ['Go API', status === 'checking' ? undefined : status !== 'error'],
    ['MongoDB', result.mongodb],
    ['Indexes', result.mongodb ? result.indexes : undefined],
    ['Redis', result.redis],
  ]
  return (
    <main className="diagnostic">
      <header>
        <span className="logo" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>{' '}
        Live Poll
      </header>
      <section>
        <small>Diagnostics &nbsp; / &nbsp; Connections</small>
        <div role="status">
          <h1>{messages[status][0]}</h1>
          <p>{messages[status][1]}</p>
        </div>
        <ul>
          {services.map(([name, available]) => (
            <li key={name}>
              {name}
              <span>
                <i
                  className={'dot ' + (available === undefined ? '' : available ? 'ok' : 'error')}
                />
                {available === undefined ? 'Unknown' : available ? 'Ready' : 'Not ready'}
              </span>
            </li>
          ))}
        </ul>
        <button
          disabled={status === 'checking'}
          onClick={() => {
            setResult({ status: 'checking' })
            setAttempt((n) => n + 1)
          }}
        >
          {status === 'ok' || status === 'checking' ? 'Check again' : 'Try Again'}
        </button>
      </section>
      <footer>
        <a href="/">Back to creator access</a>
      </footer>
    </main>
  )
}
