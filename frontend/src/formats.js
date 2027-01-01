export const types = { choice: 'Multiple Choice', rating: 'Rating', ranking: 'Ranking' }
export const formats = {
  text: 'Text',
  'datetime-local': 'Date & Time',
  date: 'Date Only',
  time: 'Time Only',
  weekday: 'Day of Week',
}
export const days = 'Monday Tuesday Wednesday Thursday Friday Saturday Sunday'.split(' ')
export const stars = ['1 ★', '2 ★', '3 ★', '4 ★', '5 ★']
export const blank = () => ({
  kind: 'choice',
  format: 'text',
  question: '',
  description: '',
  options: ['', ''],
  multi: false,
  min: 1,
  max: 0,
  low: '',
  high: '',
  lines: '',
  bulk: false,
})
export const templates = [
  ['Yes or No', '', { options: ['Yes', 'No'] }],
  [
    'Food battle',
    'What should we order?',
    { options: ['Biryani', 'Parotta', 'Dosa', 'Fried rice'] },
  ],
  [
    'Pick your favourites',
    'Which flavours should we stock?',
    { multi: true, options: ['Mango', 'Chocolate', 'Vanilla', 'Pistachio'] },
  ],
  [
    'Top three',
    'Pick three weekend activities',
    {
      multi: true,
      min: 3,
      max: 3,
      options: ['Hiking', 'Movies', 'Swimming', 'Gaming', 'Shopping'],
    },
  ],
  [
    'Meeting slots',
    'When can you join our project review?',
    { format: 'datetime-local', multi: true },
  ],
  ['Event date', 'Which dates work for our farewell?', { format: 'date', multi: true }],
  [
    'Daily stand-up',
    'What time should we start?',
    { format: 'time', options: ['09:00', '09:30', '10:00'] },
  ],
  [
    'Weekly availability',
    'Which days are you available?',
    { format: 'weekday', multi: true, options: days.slice(0, 5) },
  ],
  [
    'Service',
    'How would you rate our service?',
    { kind: 'rating', low: 'Poor', high: 'Excellent' },
  ],
  [
    'Workshop',
    'How useful was this workshop?',
    { kind: 'rating', low: 'No help', high: 'Very useful' },
  ],
  [
    'Difficulty',
    'How difficult was the exam?',
    { kind: 'rating', low: 'Very easy', high: 'Very difficult' },
  ],
  [
    'Marvel showdown',
    'Rank these Marvel heroes from strongest to weakest.',
    { kind: 'ranking', options: ['Iron Man', 'Captain America', 'Thor', 'Hulk', 'Spider-Man'] },
  ],
  [
    'Favourite foods',
    'Rank these dishes, favourite first.',
    { kind: 'ranking', options: ['Biryani', 'Parotta', 'Pizza', 'Dosa', 'Burger'] },
  ],
  [
    'Project priorities',
    'What should we improve first?',
    { kind: 'ranking', options: ['Speed', 'Accessibility', 'Design', 'Reliability'] },
  ],
]
export function paste(options, lines, append) {
  const items = lines
    .split(/\r?\n/)
    .map((x) => x.trim())
    .filter(Boolean)
  if (!items.length) throw Error('Paste one option per line.')
  const result = append ? options.map((x) => x.trim() || items.shift()).filter(Boolean) : []
  result.push(...items)
  if (result.length > 10)
    throw Error('A poll can have up to 10 options. Shorten the list and try again.')
  if (result.some((x) => [...x].length > 100)) throw Error('Use at most 100 characters per option.')
  const seen = new Set()
  for (const label of result) {
    const key = label.toLowerCase()
    if (seen.has(key)) throw Error('“' + label + '” is already in the list.')
    seen.add(key)
  }
  if (result.length === 1) result.push('')
  return result
}
export function instruction(p) {
  const { kind, min, max } = p.rules || {}
  if (kind === 'ranking') return 'Rank all options, first choice at the top'
  if (kind === 'rating') return 'Select a star to rate'
  if (max > 1)
    return min === max ? 'Select exactly ' + max : 'Select ' + min + ' to ' + max + ' options'
  return 'Choose one option'
}
export function standing(p) {
  return p.state === 'closed'
    ? 'Final Results'
    : p.rules?.kind === 'ranking'
      ? 'Live Rankings'
      : p.rules?.kind === 'rating'
        ? 'Live Ratings'
        : 'Live Standings'
}
