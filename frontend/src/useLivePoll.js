import { useEffect, useState } from 'react'
import { request } from './api'

// A delayed POST response can still contain our receipt even if the public
// count already advanced. Track public and private revisions independently.
export function mergeReceipt(prev, result) {
  if (!prev) return { ...result, receiptVersion: result.poll.version }
  const poll = result.poll.version > prev.poll.version ? result.poll : prev.poll
  if (result.poll.version < prev.receiptVersion) return { ...prev, poll }
  return { ...prev, ...result, poll, receiptVersion: result.poll.version }
}

export function notifyTabs(id) {
  if (!window.BroadcastChannel) return
  const channel = new BroadcastChannel('ballot:' + id)
  channel.postMessage('refresh')
  channel.close()
}

export function useLivePoll(id, setData) {
  const [status, setStatus] = useState('Connecting')
  useEffect(() => {
    if (!id) return
    let stream,
      timer,
      disposed = false,
      hasConnected = false
    const path = '/polls/' + id
    const channel = window.BroadcastChannel ? new BroadcastChannel('ballot:' + id) : null
    async function receipt() {
      try {
        const latest = await request(path)
        if (!disposed) setData((prev) => mergeReceipt(prev, latest))
      } catch {
        /* Public recovery continues independently of the private receipt. */
      }
    }
    if (channel) channel.onmessage = receipt
    function disconnect() {
      clearTimeout(timer)
      stream?.close()
      stream = null
    }
    function offline() {
      disconnect()
      setStatus('Reconnecting')
    }
    function watchdog() {
      clearTimeout(timer)
      timer = setTimeout(() => {
        offline()
        connect()
      }, 30000)
    }
    function connect() {
      disconnect()
      if (!navigator.onLine) {
        offline()
        return
      }
      const current = new EventSource('/api' + path + '/events')
      stream = current
      watchdog()
      current.onerror = () => {
        if (stream !== current) return
        setStatus('Reconnecting')
        if (current.readyState === EventSource.CLOSED) {
          clearTimeout(timer)
          timer = setTimeout(connect, 2500)
        }
      }
      current.onopen = () => {
        if (stream !== current) return
        if (hasConnected) receipt()
        hasConnected = true
      }
      function receive(e) {
        if (stream !== current) return
        const { status: health, poll } = JSON.parse(e.data)
        watchdog()
        setStatus(health)
        if (!poll || poll.id !== id) return
        setData((prev) => (poll.version > prev.poll.version ? { ...prev, poll } : prev))
        if (poll.state === 'closed') disconnect()
      }
      current.addEventListener('snapshot', receive)
      current.addEventListener('heartbeat', receive)
    }
    connect()
    window.addEventListener('offline', offline)
    window.addEventListener('online', connect)
    return () => {
      disposed = true
      disconnect()
      channel?.close()
      window.removeEventListener('offline', offline)
      window.removeEventListener('online', connect)
    }
  }, [id, setData])
  return status
}
