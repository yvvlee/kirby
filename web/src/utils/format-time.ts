/**
 * Formats an ISO timestamp, epoch value, or Date into a compact tabular timestamp.
 * Parameters: value is a date/time input; locale defaults to 'zh-CN'.
 * Returns: formatted local date-time string, or '-' when missing/invalid.
 * Throws: none.
 */
export function formatDateTime(
  value: string | number | Date | null | undefined,
  locale = 'zh-CN',
): string {
  if (value === null || value === undefined || value === '') return '-'
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) {
    return typeof value === 'string' ? value : '-'
  }
  return new Intl.DateTimeFormat(locale, {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
  })
    .format(date)
    .replaceAll('/', '-')
}
