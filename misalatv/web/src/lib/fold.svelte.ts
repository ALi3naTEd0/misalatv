// Which dashboard sections are folded, remembered in this browser.
const KEY = 'folded'

function load(): string[] {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(v) ? v : []
  } catch { return [] }
}

let keys = $state<string[]>(load())

export const folded = (k: string) => keys.includes(k)

export function toggleFold(k: string) {
  keys = folded(k) ? keys.filter(x => x !== k) : [...keys, k]
  try { localStorage.setItem(KEY, JSON.stringify(keys)) } catch { /* private mode: it folds for this visit only */ }
}
