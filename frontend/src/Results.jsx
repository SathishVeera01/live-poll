import { standing } from './formats'
import { Standings } from './Inputs'
import { place } from './report'
import React, { useState, useRef, useEffect } from 'react'
import { colors, percent, summary, chart, textReport, csv, save, png } from './report'

function Plot({ poll, mode }) {
  const ref = useRef(null)
  const height = mode === 'Bars' ? Math.max(138, poll.options.length * 36) : 222
  useEffect(() => {
    const canvas = ref.current
    function paint() {
      const width = canvas.clientWidth
      if (!width) return
      const scale = Math.min(devicePixelRatio || 1, 3)
      canvas.width = width * scale
      canvas.height = height * scale
      const ctx = canvas.getContext('2d')
      ctx.scale(scale, scale)
      chart(ctx, poll, mode, width, height)
    }
    const observer = new ResizeObserver(paint)
    observer.observe(canvas)
    paint()
    return () => observer.disconnect()
  }, [poll, mode, height])
  return <canvas ref={ref} style={{ width: '100%', height }} aria-hidden="true" />
}
export default function Results({ poll, owner, status }) {
  const rank = poll.rules?.kind === 'ranking',
    multi = poll.rules?.max > 1
  const [mode, setMode] = useState('Bars')
  const [message, setMessage] = useState('')
  const [manual, setManual] = useState('')
  async function exportData(kind) {
    setMessage('')
    setManual('')
    const name = 'poll-' + poll.id + '-v' + poll.version
    try {
      if (kind === 'Copy Summary') {
        const text = textReport(poll, status)
        try {
          await navigator.clipboard.writeText(text)
          setMessage('Summary copied.')
        } catch {
          setManual(text)
        }
      } else if (kind === 'Download PNG') {
        save(await png(poll, mode, status), name + '.png')
      } else save(new Blob([csv(poll, status)], { type: 'text/csv;charset=utf-8' }), name + '.csv')
    } catch {
      setMessage('Export failed. Please try again.')
    }
  }
  return (
    <section className="paper report" aria-label="Results" id="results">
      <div className="reportTop">
        <span className="eyebrow">{standing(poll)}</span>
        <b>
          {poll.total} {poll.total === 1 ? 'response' : 'responses'}
        </b>
      </div>
      <h2>{summary(poll)}</h2>
      {rank && <Standings poll={poll} />}
      {multi && <p>{poll.options.reduce((s, x) => s + x.count, 0)} selections · % of voters</p>}
      <div className="modes" role="group" aria-label="Chart style">
        {['Bars', 'Columns', 'Doughnut', 'Table']
          .filter((m) => m !== 'Doughnut' || (!rank && !multi))
          .map((m) => (
            <button key={m} aria-pressed={m === mode} onClick={() => setMode(m)}>
              {m}
            </button>
          ))}
      </div>
      {mode !== 'Table' && <Plot poll={poll} mode={mode} />}
      <table aria-label="Results by option">
        <thead>
          <tr>
            <th>Option</th>
            <th>{rank ? 'Points' : 'Votes'}</th>
            <th>{rank ? 'Rank' : 'Share'}</th>
          </tr>
        </thead>
        <tbody>
          {poll.options.map((o, i) => (
            <tr key={o.id}>
              <th scope="row">
                <div className="legend">
                  <b style={{ background: colors[i] }}>{o.id}</b>
                  <span>{o.label}</span>
                </div>
              </th>
              <td>{o.count}</td>
              <td>{rank ? place(poll, o) : percent(o.count, poll.total) + '%'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {owner && (
        <div className="exports">
          {['Download PNG', 'Download CSV', 'Copy Summary'].map((x) => (
            <button type="button" key={x} className="btn" onClick={() => exportData(x)}>
              {x}
            </button>
          ))}
        </div>
      )}
      {owner && message && <small role="status">{message}</small>}
      {owner && manual && (
        <label>
          Copy this snapshot manually
          <textarea readOnly value={manual} onFocus={(e) => e.target.select()} />
        </label>
      )}
    </section>
  )
}
