export const colors = [
  '#5946df',
  '#058678',
  '#bc4c13',
  '#b8316b',
  '#2574cc',
  '#82651e',
  '#9146bf',
  '#337944',
  '#c04141',
  '#45607d',
]
export const percent = (count, total) => (total ? Math.round((count * 100) / total) : 0)
export function summary(p) {
  const closed = p.state === 'closed'
  if (!p.total) return closed ? 'This poll closed without votes.' : 'Waiting for the first vote.'
  if (p.rules?.kind === 'rating')
    return (
      (p.options.reduce((sum, o, i) => sum + (i + 1) * o.count, 0) / p.total).toFixed(1) +
      ' / 5 average rating'
    )
  if (p.rules?.kind === 'ranking') {
    const top = Math.max(...p.options.map((o) => o.count))
    const winners = p.options.filter((o) => o.count === top)
    return (
      (winners.length === 1
        ? winners[0].label + (closed ? ' finished first' : ' leads')
        : winners.length + ' tied for first') +
      ' · ' +
      top +
      ' points'
    )
  }
  const [first, second] = [...p.options].sort((a, b) => b.count - a.count)
  const tied = p.options.filter((o) => o.count === first.count)
  if (tied.length > 1)
    return (
      (tied.length === 2 ? tied.map((t) => t.label).join(' and ') : tied.length + ' options') +
      (closed ? ' tied' : ' are tied') +
      ' for first with ' +
      first.count +
      (first.count === 1 ? ' vote' : ' votes') +
      ' each.'
    )
  const gap = first.count - second.count
  return (
    first.label +
    (closed ? ' finished first' : ' leads') +
    ' by ' +
    gap +
    (gap === 1 ? ' vote.' : ' votes.')
  )
}
function stamp(p, status) {
  return [
    p.state === 'closed' ? 'Final results' : 'Snapshot · ' + p.state + ' · ' + status,
    new Date().toISOString(),
    ...(p.rules?.max > 1 ? ['% of voters'] : []),
    p.total + (p.total === 1 ? ' vote' : ' votes'),
  ].join('   /   ')
}
export function textReport(p, status) {
  return [
    p.question,
    stamp(p, status),
    summary(p),
    ...p.options.map((o) =>
      p.rules?.kind === 'ranking'
        ? o.label + ' — ' + o.count + ' points'
        : o.label + ' — ' + o.count + ' (' + percent(o.count, p.total) + '%)',
    ),
  ].join('\n')
}
// Protect spreadsheet users from active formulas and escape embedded quotes.
function cell(v) {
  const text = String(v)
  return (
    '"' + (/^[\s\uFEFF]*[=+@\-＝＋＠－]/u.test(text) ? "'" : '') + text.replaceAll('"', '""') + '"'
  )
}
export function csv(p, status) {
  const time = new Date().toISOString()
  return (
    '\ufeff' +
    [
      [
        'Question',
        'State',
        'Connection',
        'Exported UTC',
        'Option',
        p.rules?.kind === 'ranking' ? 'Points' : 'Votes',
        p.rules?.kind === 'ranking' ? 'Rank' : 'Percent',
        'Total',
      ],
      ...p.options.map((o) => [
        p.question,
        p.state,
        p.state === 'closed' ? 'Final' : status,
        time,
        o.label,
        o.count,
        p.rules?.kind === 'ranking' ? place(p, o) : percent(o.count, p.total),
        p.total,
      ]),
    ]
      .map((row) => row.map(cell).join(','))
      .join('\r\n')
  )
}
export function save(blob, name) {
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 30000)
}

// Use the same drawing routine for the page and a clean exported snapshot.
// Keys map to full labels in the visible and exported results tables.
export function chart(ctx, p, mode, w, h) {
  const list = p.options,
    n = list.length,
    ranking = p.rules?.kind === 'ranking',
    total = ranking ? p.total * n : p.total
  const font = Math.min(16, w / Math.max(20, n * 2.7))
  ctx.font = 'bold ' + font + 'px system-ui'
  ctx.fillStyle = '#20233f'
  function line(x, y, width, height, color, r = 6) {
    ctx.fillStyle = color
    ctx.beginPath()
    ctx.roundRect(x, y, width, height, r)
    ctx.fill()
  }
  if (mode === 'Doughnut') {
    const r = Math.min(w, h) * 0.34
    ctx.lineWidth = r * 0.38
    function arc(a, b, color) {
      ctx.strokeStyle = color
      ctx.beginPath()
      ctx.arc(w / 2, h / 2, r, a, b)
      ctx.stroke()
    }
    arc(0, 2 * Math.PI, '#ececf7')
    let angle = -Math.PI / 2
    list.forEach((o, i) => {
      if (!o.count) return
      const end = angle + (2 * Math.PI * o.count) / total
      arc(angle, end, colors[i])
      if (o.count / total > 0.07) {
        ctx.textAlign = 'center'
        ctx.fillStyle = 'white'
        ctx.fillText(
          o.id,
          w / 2 + Math.cos((angle + end) / 2) * r,
          h / 2 + Math.sin((angle + end) / 2) * r + 5,
        )
      }
      angle = end
    })
    ctx.textAlign = 'center'
    ctx.fillStyle = '#171b3f'
    ctx.font = 'bold 30px system-ui'
    ctx.fillText(total, w / 2, h / 2 + 4)
    ctx.font = '14px system-ui'
    ctx.fillText(total === 1 ? 'vote' : 'votes', w / 2, h / 2 + 25)
    return
  }
  if (mode === 'Columns') {
    const step = w / n,
      base = h - 30
    for (let i = 0; i <= 4; i++) line(0, base - (i * (base - 30)) / 4, w, 1, '#e6e7f2', 0)
    list.forEach((o, i) => {
      const x = step * (i + 0.5),
        bar = Math.min(step * 0.65, 68),
        height = ((base - 30) * o.count) / (total || 1)
      if (height) line(x - bar / 2, base - height, bar, height, colors[i])
      ctx.textAlign = 'center'
      ctx.fillStyle = '#25274a'
      ctx.fillText(o.id, x, h - 6)
      ctx.fillText(
        ranking ? String(o.count) : percent(o.count, total) + '%',
        x,
        base - height - 8,
        step - 1,
      )
    })
    return
  }
  list.forEach((o, i) => {
    const y = (h / n) * (i + 0.5),
      width = w - 88
    ctx.textAlign = 'left'
    ctx.fillStyle = '#25274a'
    ctx.fillText(o.id, 2, y + 5)
    line(28, y - 9, width, 18, '#eeeff7', 8)
    if (o.count) line(28, y - 9, (width * o.count) / total, 18, colors[i], 8)
    ctx.textAlign = 'right'
    ctx.fillStyle = '#25274a'
    ctx.fillText(ranking ? String(o.count) : percent(o.count, total) + '%', w - 1, y + 5)
  })
}
export function png(p, mode, status) {
  const c = document.createElement('canvas'),
    ctx = c.getContext('2d')
  const rows = []
  let y = 48
  function add(text, size, width = 804, x = 48, color = '#20233f', bold = false) {
    const font = (bold ? '700 ' : '500 ') + size + 'px system-ui'
    ctx.font = font
    let line = ''
    const push = () => {
      y += size * 1.38
      rows.push({ line, font, x, y, color })
      line = ''
    }
    for (const char of text) {
      if (char === '\n' || ctx.measureText(line + char).width > width) push()
      if (char !== '\n') line += char
    }
    push()
  }
  add('LIVE POLL    /    ' + mode.toUpperCase(), 18, 804, 48, '#5946df', true)
  y += 14
  add(p.question, 31, 804, 48, '#20233f', true)
  y += 10
  add(stamp(p, status), 17)
  const top = y + 24,
    h = mode === 'Table' ? 0 : mode === 'Bars' ? Math.max(155, 42 * p.options.length) : 310
  y = top + h + 4
  for (const [i, o] of p.options.entries()) {
    y += 14
    const start = y
    add(o.id, 20, 44, 48, colors[i], true)
    y = start
    add(
      p.rules?.kind === 'ranking'
        ? o.count + ' pts'
        : o.count + '   ·   ' + percent(o.count, p.total) + '%',
      20,
      155,
      700,
    )
    y = start
    add(o.label, 20, 600, 90)
  }
  y += 28
  add(summary(p), 21, 804, 48, '#4337a4', true)
  c.width = 1800
  c.height = Math.ceil((y + 54) * 2)
  ctx.scale(2, 2)
  ctx.fillStyle = 'white'
  ctx.fillRect(0, 0, c.width, c.height)
  ctx.save()
  ctx.translate(48, top)
  if (h) chart(ctx, p, mode, 804, h)
  ctx.restore()
  for (const row of rows) {
    ctx.font = row.font
    ctx.fillStyle = row.color
    ctx.fillText(row.line, row.x, row.y)
  }
  return new Promise((resolve, reject) =>
    c.toBlob((b) => (b ? resolve(b) : reject(new Error('Image unavailable')))),
  )
}

export function place(p, o) {
  return p.total ? 1 + p.options.filter((x) => x.count > o.count).length : '–'
}
