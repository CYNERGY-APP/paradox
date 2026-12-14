const API_BASE = '/api'

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

// The Go server answers unknown routes and methods without a JSON body, which usually
// means the frontend is newer than the running backend.
function fallbackMessage(status: number): string {
  if (status === 404 || status === 405) {
    return `The backend does not support this action (HTTP ${status}). Restart it to load the latest version.`
  }
  return `Request failed with HTTP ${status}`
}

export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response
  try {
    response = await fetch(`${API_BASE}${path}`, {
      ...init,
      headers: { 'Content-Type': 'application/json', ...init.headers },
    })
  } catch (error) {
    throw new ApiError(`Cannot reach the Paradox API: ${(error as Error).message}`, 0)
  }
  const body = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(body?.error ?? fallbackMessage(response.status), response.status)
  }
  return body as T
}
