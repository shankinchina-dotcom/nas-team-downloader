/** Matches backend ListTasks / ListFiles: ORDER BY id DESC LIMIT 200 */
export const LIST_DISPLAY_LIMIT = 200

/** When the client holds a full page, warn that older rows are truncated. */
export function listLimitHint(count: number, limit: number = LIST_DISPLAY_LIMIT): string {
  return count >= limit ? `仅显示最近 ${limit} 条` : ''
}
