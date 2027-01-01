export async function request(path, body) {
  let response
  try {
    response = await fetch('/api' + path, {
      method: body ? 'POST' : 'GET',
      headers: body ? { 'Content-Type': 'application/json', 'X-Poll-Request': '1' } : {},
      body: body ? JSON.stringify(body) : undefined,
      cache: 'no-store',
      signal: AbortSignal.timeout(10000),
    })
    if (response.status === 204) return
    if (!response.headers.get('content-type')?.includes('application/json')) throw new Error()
  } catch {
    throw new Error('Cannot reach the Go API. Check the service status and try again.')
  }
  const data = await response.json()
  if (!response.ok)
    throw Object.assign(new Error(data.message), { status: response.status, code: data.code })
  return data
}
