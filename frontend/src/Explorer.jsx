import React, { useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { Rating, Ranking, Standings } from './Inputs'
import Results from './Results'
import { summary } from './report'
const features = [
  ['★', 'Collect Ratings', 'How was the workshop?'],
  ['◉', 'Multiple Choice', 'Pick up to two dishes for lunch.'],
  ['◷', 'Find a Time', 'Which days work for you?'],
  ['⇅', 'Rank Choices', 'What should we improve first?'],
  ['▥', 'Live Visualisations', 'Which workshop should we run?'],
  ['↗', 'Share & Export', 'Which workshop should we run?'],
]
function Sample({ index }) {
  const [selection, select] = useState('')
  const [extra, add] = useState(0)
  const labels = [
    ['1 ★', '2 ★', '3 ★', '4 ★', '5 ★'],
    ['Biryani', 'Parotta', 'Dosa', 'Pizza'],
    ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'],
    ['Speed', 'Design', 'Accessibility'],
    ['Robotics', 'AI', 'Design'],
  ][Math.min(index, 4)]
  const counts = [
    [0, 1, 1, 4, 4],
    [5, 4, 3, 1],
    [3, 5, 4, 5, 2],
    [6, 5, 7],
    [8 + extra, 6, 4],
  ][Math.min(index, 4)]
  const poll = {
    id: 'sample',
    question: features[index][2],
    version: extra,
    state: 'open',
    total: index >= 4 ? 18 + extra : index === 3 ? 4 : 10 + Number(!!selection),
    rules: {
      kind: index === 0 ? 'rating' : index === 3 ? 'ranking' : 'choice',
      low: 'Poor',
      high: 'Excellent',
    },
    options: labels.map((label, i) => {
      const id = 'ABCDE'[i],
        pos = selection.indexOf(id)
      return { id, label, count: counts[i] + (pos < 0 ? 0 : index === 3 ? 3 - pos : 1) }
    }),
  }
  return (
    <>
      <h3>{poll.question}</h3>
      {index === 0 ? (
        <>
          <Rating {...{ poll, selection, select }} />
          <div className="sampleScore" role="status">
            {summary(poll)} · {poll.total} ratings
          </div>
        </>
      ) : index === 3 ? (
        <>
          <Ranking {...{ poll, selection, select }} />
          <Standings poll={poll} />
        </>
      ) : index < 3 ? (
        <div className="ballot">
          {poll.options.map((o) => {
            const active = selection.includes(o.id)
            return (
              <button
                key={o.id}
                className={'resultRow' + (active ? ' picked' : '')}
                aria-pressed={active}
                disabled={!active && index === 1 && selection.length >= 2}
                style={{ '--share': (o.count / poll.total) * 100 + '%' }}
                onClick={() => select(active ? selection.replace(o.id, '') : selection + o.id)}
              >
                {active ? '✓' : '＋'} {o.label}
                <b>{o.count}</b>
              </button>
            )
          })}
          <p role="status">{summary(poll)}</p>
        </div>
      ) : (
        <>
          {index === 4 ? (
            <button className="btn" onClick={() => add((x) => x + 1)}>
              ＋ Simulate a Robotics Vote
            </button>
          ) : (
            <div className="sampleQR">
              <QRCodeSVG
                value={location.origin}
                size={100}
                marginSize={3}
                title="Sample QR for the homepage"
              />
              <p>
                This example opens the homepage. Download the sample chart or spreadsheet below.
              </p>
            </div>
          )}
          <Results poll={poll} status="Sample" owner={index === 5} />
        </>
      )}
      <button
        className="add"
        onClick={() => {
          select('')
          add(0)
        }}
      >
        Reset Sample
      </button>
    </>
  )
}
export default function Explorer() {
  const [index, set] = useState(1)
  return (
    <section className="work explorer81">
      <span className="eyebrow">Interactive Tour</span>
      <h2>What Can You Do With Live Poll?</h2>
      <p>Try a feature with sample data. Your changes stay on this page.</p>
      <div className="tour81">
        <div className="featureList">
          {[1, 2, 3, 0, 4, 5].map((i) => {
            const [icon, name] = features[i]
            return (
              <button key={name} aria-pressed={i === index} onClick={() => set(i)}>
                <span aria-hidden="true">
                  {i === 5 ? (
                    <svg
                      width="18"
                      height="18"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="2"
                    >
                      <path d="M5 19 19 5M6 5H19V18" />
                    </svg>
                  ) : (
                    icon
                  )}
                </span>
                {name}
              </button>
            )
          })}
        </div>
        <div className="paper demo81">
          <span className="eyebrow">Sample · {features[index][1]}</span>
          <Sample key={index} index={index} />
        </div>
      </div>
    </section>
  )
}
