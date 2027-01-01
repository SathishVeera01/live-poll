import { randomBytes } from 'node:crypto'
import { writeFileSync } from 'node:fs'
const path = new URL('../.env.preview', import.meta.url)
const key = () => randomBytes(32).toString('hex')
try {
  writeFileSync(path, 'VOTER_SIGNING_KEY=' + key() + '\nVOTER_DERIVATION_KEY=' + key() + '\n', {flag:'wx', mode:0o600})
  console.log('Created .env.preview for local use. Keep this file private.')
} catch (e) {
  if (e.code !== 'EEXIST') throw e
  console.log('Keeping existing preview keys.')
}
