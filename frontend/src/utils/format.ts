const dateFormatter = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' })

export function formatDate(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : dateFormatter.format(date)
}

/** Collapses the middle of a long path so both the root and the folder name stay readable. */
export function shortenPath(path: string, keepStart = 2, keepEnd = 2): string {
  const segments = path.split('/')
  const leading = path.startsWith('/') ? 1 : 0
  if (segments.length - leading <= keepStart + keepEnd + 1) return path
  const head = segments.slice(0, leading + keepStart)
  const tail = segments.slice(-keepEnd)
  return [...head, '…', ...tail].join('/')
}
