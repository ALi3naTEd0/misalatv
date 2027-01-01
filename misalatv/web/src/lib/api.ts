// Types and calls for MiSalaTV's /api/v1 (internal/api in the Go module).

export interface Quality {
  resolution?: string
  /** UHD (4K) or HD (1080p, 720p) */
  grade?: string
  codec?: string
  hdr?: string
  width?: number
  height?: number
  label: string
  /** "Dolby Digital+ 5.1 · 640 kbps" */
  audio?: string
}

export interface Link { site: 'imdb' | 'tmdb' | 'trakt' | 'simkl'; name: string; url: string }

export interface Delivery { status: string; error?: string; updated_at: string }

export interface Item {
  peek?: boolean // it barely showed: not what you watched last
  id: number
  kind: 'movie' | 'episode'
  title: string
  year?: number
  season?: number // not there for a special: season 0
  episode?: number
  episode_title?: string
  poster?: string
  runtime_min?: number
  runtime_estimated?: boolean
  guessed?: boolean
  ids: { tmdb?: number; tvdb?: number; imdb?: string }
  links: Link[]
  deliveries: Record<string, Delivery>
}

export interface Session {
  id: number
  device: { id: number; kind: string; name: string }
  app: { id: string; name: string }
  started_at: string
  ended_at?: string
  last_seen_at: string
  open: boolean
  hidden?: string
  played_secs: number
  position_secs?: number
  live_position_secs?: number
  hint?: { title?: string; subtitle?: string; season?: number; episode?: number }
  quality?: Quality
  items: Item[]
  progress?: number
  progress_estimated?: boolean // the app does not say its place: by where you left it and what has played since
  duration_secs?: number // the video's length as the device says it (a browser), while open
  ends_at?: string
  auto_next_from?: number
  /** Not recorded but read live from a source ("plex", id 0): cannot be identified or hidden. */
  live?: string
  /** The service whose profile history was read after this ended without it: probably someone else's. */
  not_in_profile?: string
  paused?: boolean
  ad?: boolean // in an ad break right now
}

export interface Sessions { server_time: string; sessions: Session[]; rev?: string }

/** Settings → Backup: the daily encrypted copy in your account. */
export interface CopyState { on: boolean; linked: boolean; has_code: boolean; working?: boolean; last?: string; error?: string; away?: boolean; home?: string }
export interface CloudCopy { id: string; name: string; size: number; at: string; here: boolean }
/** Settings → Your account: the one this MiSalaTV is linked to, or the code to type there. */
export interface CloudState { state: 'off' | 'waiting' | 'linked'; relay?: boolean; code?: string; expires?: string; account?: string; name?: string; site: string; error?: string }
export interface Status {
  version: string
  /** Settings shows each device's Test mode switch (test_mode in config.toml, or a device in test mode). */
  test_mode?: boolean
  server_time: string
  sinks: string[]
  read_only: boolean
  devices: DeviceInfo[]
  identify: boolean
  discord: 'on' | 'dry-run' | 'off'
  setup_needed?: boolean
  /** Destinations that follow playback live (scrobble). */
  live?: string[]
  /** The Discord app is open and showing your status. */
  discord_live?: boolean
  /** Phones or tablets asking to come in (remote access). */
  remote_waiting?: number
  /** Linked to a misala.tv account. */
  cloud?: { state: 'off' | 'waiting' | 'linked'; account?: string; relay?: boolean; name?: string }
  /** How this copy gets new versions; absent on a hand build. */
  update?: { how: 'self' | 'package' | 'system' | 'docker' | 'store'; latest?: string; auto: boolean; working?: boolean; error?: string }
  /** The dashboard build the server has: another one than this page's means an update. */
  ui?: string
}

export interface DeviceState { state: 'playing' | 'paused' | 'idle' | 'off' | 'waiting'; since?: string; app?: string; model?: string; app_linked?: boolean; app_version?: string }
/** test: in test mode, what it plays is kept apart from your history and sends. */
export interface DeviceInfo { id: number; kind: string; name: string; linked?: string; state?: DeviceState; test?: boolean }
export interface FoundDevice { kind: 'androidtv'; name: string; host: string; model?: string; adb: boolean; added_as?: string }
export interface SinkSetup {
  on: boolean; available: boolean; via?: string; note?: string
  /** MiSalaTV has its own app there: Connect signs in with a code. */
  can_sign_in?: boolean
  /** Signed in from MiSalaTV (not from your Simkl folder). */
  own?: boolean
  account?: string
  /** Follows playback as it happens (scrobble); else each title goes when you finish it. */
  live?: boolean
  /** Signed in without leave to send: Connect again. */
  reconnect?: boolean
}

export interface SignIn {
  service: string
  state: 'idle' | 'waiting' | 'connected' | 'expired' | 'error'
  user_code?: string
  url?: string
  /** The same page with the code already filled in. */
  direct?: string
  /** An image of a QR code that opens the page (Plex). */
  qr?: string
  expires_at?: string
  account?: string
  error?: string
}
export interface SetupState {
  needed: boolean
  language: string
  region: string
  country: string
  tmdb: { set: boolean; built_in: boolean }
  plex: { on: boolean; url: string; found: boolean; account?: boolean; error?: string }
  netflix: boolean
  trakt: SinkSetup
  simkl: SinkSetup
  /** Your Discord status: on, and whether the Discord app is open and showing it. */
  discord: { on: boolean; connected: boolean }
  /** How much of the runtime counts as watched: 80, 85 or 90. */
  watched_percent: number
  /** You use a VPN: other countries' catalogs of your services count. */
  vpn: boolean
}
export interface SetupChange {
  language?: string
  region?: string
  tmdb_key?: string
  plex?: { url?: string; token?: string; detect?: boolean; off?: boolean }
  netflix?: boolean
  trakt?: boolean
  simkl?: boolean
  discord?: boolean
  live_trakt?: boolean
  live_simkl?: boolean
  watched_percent?: number
  vpn?: boolean
  auto_update?: boolean
  done?: boolean
}
export interface PrimeStatus { saved: boolean; saved_at?: string; works: boolean; profiles?: string[]; reading?: string; profile?: string; confirmed: boolean; unmatched: number; resting?: boolean; last_read?: string; next_read?: string; wait_until?: string; picking: boolean; connecting: boolean; message?: string; error?: string }
export interface NetflixStatus { enabled: boolean; saved: boolean; saved_at?: string; profile?: string; connecting: boolean; message?: string; error?: string }

export interface ServiceInfo { key: string; name: string; free?: 'library' | 'free' | 'ads'; plan?: string }
export interface Price { amount: number; currency: string; period: 'month' | 'year'; monthly: number }
export interface ServiceHours extends ServiceInfo { hours: number; price?: Price; per_hour?: number; shared?: boolean }

/** A service you pay for that the last 30 days say may not be worth it. */
export interface Review extends ServiceInfo {
  verdict: 'unused' | 'little' | 'pricey'
  hours: number
  price: Price
  per_hour?: number
  last_used?: string
  than?: ServiceInfo
  times?: number
}

export interface Insights {
  days: number
  from: string
  first_seen?: string
  hours: number
  sessions: number
  movies: { n: number; hours: number }
  episodes: { n: number; hours: number }
  sent: number
  services: ServiceHours[]
  weeks: { start: string; hours: number }[]
  top_shows: { tmdb: number; title: string; poster?: string; episodes: number; hours: number }[]
  currency: string
  review?: Review[]
}

export interface ServiceRow extends ServiceHours { devices: string[]; profile?: string; profile_from?: 'you' | 'netflix'; added?: boolean; shared?: boolean; lifetime?: boolean }
export interface Services { currency: string; services: ServiceRow[] }

export interface UpNext {
  tmdb: number
  title: string
  poster?: string
  season: number
  episode: number
  episode_title?: string
  service: ServiceInfo
  last_at: string
  progress?: number // 0-1, of an episode left unfinished
  left_min?: number
}

export interface News {
  tmdb: number
  title: string
  poster?: string
  season: number
  episode: number
  episode_title?: string
  air_date: string
  upcoming: boolean
  service: ServiceInfo
}

export interface Recap {
  year: number
  from?: string
  hours: number
  days: number
  movies: { n: number; hours: number }
  episodes: { n: number; hours: number }
  shows: number
  top_shows: { tmdb: number; title: string; poster?: string; episodes: number; hours: number }[]
  top_movies: { tmdb: number; title: string; year?: number; poster?: string; hours: number }[]
  services: ServiceHours[]
  busiest_day?: { date: string; hours: number; titles: number }
  busiest_month?: { month: number; hours: number }
  streak: number
  peak_hour?: number
}

/** A title's artwork: the wide picture, a poster with no words on it, its logo. */
export interface Art { overview?: string; backdrop?: string; plain_poster?: string; logo?: string; genres?: string[]; year?: number }

export interface Facts {
  overview?: string; directors?: string[]; creators?: string[]; writers?: string[]
  cast?: { name: string; role?: string; photo?: string }[]
  genres?: string[]; countries?: string[]; language?: string; original_title?: string; rated?: string; networks?: string[]
  released?: string; runtime_min?: number; seasons?: number; episodes?: number; ended?: boolean; rating?: number
}

export interface ForYou {
  kind: 'movie' | 'show'
  tmdb: number
  title: string
  year?: number
  poster?: string
  overview?: string
  services: ServiceInfo[]
  because: string
}

export interface ListItem {
  kind: 'movie' | 'show'
  tmdb: number
  title: string
  year?: number
  poster?: string
  overview?: string
  /** Where it is on your lists: misalatv, trakt, simkl, plex. */
  from: string[]
  services: ServiceInfo[]
  /** When one of your services got it, if after MiSalaTV first looked. */
  arrived?: string
  new_on?: string
  /** Yours only in other countries (the US first): with a VPN. */
  vpn?: (ServiceInfo & { countries: string[] })[]
  /** Already on your own Plex server. */
  plex?: boolean
}

/** Where to watch a title: a service, in a country. */
export interface Place { service: string; country?: string; how: 'stream' | 'free' | 'buy' | 'plex'; vpn?: boolean; logo?: string; link?: string }
export interface QueueItem {
  kind: 'movie' | 'show'
  tmdb: number
  title: string
  year?: number
  poster?: string
  overview?: string
  place?: Place
  /** It left that place; instead is where it is now, if anywhere of yours. */
  gone?: boolean
  /** Without gone: that service got it in your country too, no VPN needed. */
  instead?: Place
  unknown?: boolean
}
export interface WhereRow { provider: number; name: string; logo?: string; yours?: boolean; stream?: string[]; free?: string[]; buy?: string[] }
export interface WhereTo { region?: string; vpn?: boolean; no_vpn?: string[]; rows: WhereRow[]; links?: Record<string, string> }
export interface Result { kind: 'movie' | 'tv'; tmdb: number; title: string; original_title?: string; year?: number; poster?: string; overview?: string }
export interface Show { tmdb: number; title: string; year?: number; poster?: string; seasons: { number: number; episodes: number }[] }
export interface Episode { number: number; name?: string; runtime_min?: number; air_date?: string; watched?: boolean }

export interface AutoResult { identified: boolean; pending?: boolean; message?: string; session?: Session }
export interface IdentifyRequest { kind: 'movie' | 'tv'; tmdb: number; season?: number; episodes?: number[]; remember?: boolean }

export interface RatingView { rating: number; source?: string }
export interface Ratings { ratings: Record<string, RatingView>; send: string[]; can_send: string[] }
export interface ImportCount { source: string; movies: number; shows: number; episodes: number; ratings: number }
export interface ImportJob { source: string; state: 'matching' | 'done' | 'failed'; titles: number; done: number; watched: number; ratings: number; missed?: string[]; missed_count: number; error?: string; finished?: string }
export interface ImportState { job?: ImportJob; imports: ImportCount[] }

export interface RemoteDevice { id: string; name: string; added: string; seen?: string }
export interface PairRequest { id: string; code: string; name: string; ip: string; at: string; kind?: string; typed?: boolean }
export interface RemoteState { on: boolean; fixed?: boolean; urls?: string[]; browser_relay?: string; pending: PairRequest[]; devices: RemoteDevice[]; here: boolean; error?: string }
export interface JellyfinState { state: 'off' | 'waiting' | 'linked' | 'error'; url?: string; code?: string; user?: string; error?: string }
export interface Pair { id?: string; code?: string; key?: boolean; state: 'waiting' | 'allowed' | 'refused' | 'expired' }

/** This phone or tablet has not been allowed in yet (remote access): the
 * dashboard shows its code instead. */
export class NeedsPairing extends Error {}

/** Paths are relative to the page: at home it is /, through misala.tv /c/<id>/. */
const rel = (path: string) => path.replace(/^\//, '')

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const r = await fetch(rel(path), {
    method,
    headers: body === undefined ? { Accept: 'application/json' } : { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (r.status === 401 && r.headers.get('X-MiSalaTV-Pair')) throw new NeedsPairing((await r.text()).trim())
  if (!r.ok) throw new Error((await r.text()).trim() || `${path}: ${r.status}`)
  return r.status === 204 ? (undefined as T) : r.json()
}
const get = <T>(path: string) => call<T>('GET', path)

/** The video players of the computer MiSalaTV runs on. */
export interface PlayersState { on: boolean; os: string; desktop: boolean; mpv: boolean; vlc: '' | 'off' | 'linked' }

export const api = {
  status: () => get<Status>('/api/v1/status'),
  now: (test = false) => get<Sessions>(`/api/v1/now${test ? '?profile=test' : ''}`),
  history: (days: number, test = false) => get<Sessions>(`/api/v1/history?days=${days}${test ? '&profile=test' : ''}`),
  insights: (days: number) => get<Insights>(`/api/v1/insights?days=${days}`),
  upNext: () => get<UpNext[]>('/api/v1/upnext'),
  hideUpNext: (n: { tmdb: number; season: number; episode: number }) =>
    call<void>('POST', `/api/v1/upnext/${n.tmdb}/hide`, { season: n.season, episode: n.episode }),
  forYou: () => get<ForYou[]>('/api/v1/foryou'),
  news: () => get<News[]>('/api/v1/news'),
  recap: (year: number) => get<Recap>(`/api/v1/recap?year=${year}`),
  art: (kind: 'movie' | 'show', tmdb: number) => call<Art>('GET', `/api/v1/art/${kind}/${tmdb}`),
  facts: (kind: 'movie' | 'show', tmdb: number) => call<Facts>('GET', `/api/v1/facts/${kind}/${tmdb}`),
  linkBrowser: (name: string) => call<{ token: string }>('POST', '/api/v1/browser/link', { name }),
  hideForYou: (kind: string, tmdb: number) => call<void>('POST', `/api/v1/foryou/${kind}/${tmdb}/hide`),
  watchlist: () => get<ListItem[]>('/api/v1/watchlist'),
  where: (kind: string, tmdb: number) => get<WhereTo>(`/api/v1/where/${kind}/${tmdb}`),
  watchlistFresh: () => get<ListItem[]>('/api/v1/watchlist?fresh=1'),
  addToList: (kind: string, tmdb: number) => call<void>('POST', '/api/v1/watchlist', { kind, tmdb }),
  queue: () => get<QueueItem[]>('/api/v1/queue'),
  enqueue: (kind: string, tmdb: number, p?: Place) =>
    call<QueueItem[]>('POST', '/api/v1/queue', { kind, tmdb, service: p?.service, country: p?.country, how: p?.how }),
  dequeue: (kind: string, tmdb: number) => call<void>('DELETE', `/api/v1/queue/${kind}/${tmdb}`),
  orderQueue: (order: { kind: string; tmdb: number }[]) => call<void>('PUT', '/api/v1/queue/order', order),
  removeFromList: (kind: string, tmdb: number) => call<void>('DELETE', `/api/v1/watchlist/${kind}/${tmdb}`),
  services: () => get<Services>('/api/v1/services'),
  search: (q: string) => get<Result[]>(`/api/v1/search?q=${encodeURIComponent(q)}`),
  show: (tmdb: number) => get<Show>(`/api/v1/shows/${tmdb}`),
  season: (tmdb: number, n: number) => get<Episode[]>(`/api/v1/shows/${tmdb}/seasons/${n}`),
  identify: (id: number, req: IdentifyRequest) => call<Session>('POST', `/api/v1/sessions/${id}/identify`, req),
  autoIdentify: (id: number) => call<AutoResult>('POST', `/api/v1/sessions/${id}/auto`),
  markFinished: (id: number) => call<Session>('POST', `/api/v1/sessions/${id}/finished`, {}),
  setHidden: (id: number, hidden: boolean, notMine = false) => call<Session>('POST', `/api/v1/sessions/${id}/hidden`, { hidden, not_mine: notMine }),
  setPrice: (key: string, price: number, currency: string, period: string) =>
    call<Services>('PUT', `/api/v1/services/${encodeURIComponent(key)}`, { price, currency, period }),
  setLifetime: (key: string, lifetime: boolean) => call<Services>('PUT', `/api/v1/services/${encodeURIComponent(key)}`, { price: 0, lifetime }),
  setShared: (key: string, shared: boolean) => call<Services>('PUT', `/api/v1/services/${encodeURIComponent(key)}`, { price: 0, shared }),
  addService: (name: string) => call<Services>('POST', '/api/v1/services', { name }),
  removeService: (key: string) => call<Services>('DELETE', `/api/v1/services/${encodeURIComponent(key)}`),
  setCurrency: (value: string) => call<void>('PUT', '/api/v1/settings/currency', { value }),
  updateNow: () => call<void>('POST', '/api/v1/update'),
  checkUpdate: () => call<void>('POST', '/api/v1/update/check'),
  setup: () => get<SetupState>('/api/v1/setup'),
  applySetup: (ch: SetupChange) => call<SetupState>('PUT', '/api/v1/setup', ch),
  scan: () => get<FoundDevice[]>('/api/v1/setup/scan'),
  removeBrowser: (id: number) => call<{ removed: boolean }>('DELETE', `/api/v1/devices/${id}`),
  unlinkApp: (id: number) => call<{ unlinked: boolean }>('DELETE', `/api/v1/devices/${id}/app`),
  renameBrowser: (id: number, name: string) => call<{ name: string }>('PUT', `/api/v1/devices/${id}/name`, { name }),
  setDeviceTest: (id: number, test: boolean) => call<{ test: boolean }>('PUT', `/api/v1/devices/${id}/test`, { test }),
  addDevice: (kind: string, host: string, name: string) => call<{ id: number }>('POST', '/api/v1/setup/devices', { kind, host, name }),
  netflix: () => get<NetflixStatus>('/api/v1/netflix'),
  startSignIn: (service: string) => call<SignIn>('POST', `/api/v1/signin/${service}`, {}),
  signInStatus: (service: string) => get<SignIn>(`/api/v1/signin/${service}`),
  signOut: (service: string) => call<SignIn>('DELETE', `/api/v1/signin/${service}`),
  remote: () => get<RemoteState>('/api/v1/remote'),
  jellyfin: () => get<JellyfinState>('/api/v1/jellyfin'),
  linkJellyfin: (url: string) => call<JellyfinState>('POST', '/api/v1/jellyfin/link', { url }),
  unlinkJellyfin: () => call<JellyfinState>('DELETE', '/api/v1/jellyfin'),
  emby: () => get<JellyfinState>('/api/v1/emby'),
  linkEmby: (e: { url: string; user: string; password: string }) => call<JellyfinState>('POST', '/api/v1/emby', e),
  unlinkEmby: () => call<JellyfinState>('DELETE', '/api/v1/emby'),
  addKodi: (k: { host: string; user: string; password: string; name: string }) => call<{ id: number }>('POST', '/api/v1/kodi', k),
  removeKodi: (id: number) => call<void>('DELETE', `/api/v1/kodi/${id}`),
  players: () => get<PlayersState>('/api/v1/players'),
  setPlayers: (on: boolean) => call<PlayersState>('PUT', '/api/v1/players', { on }),
  linkVLC: (password: string) => call<PlayersState>('POST', '/api/v1/players/vlc', { password }),
  setRemote: (on: boolean) => call<RemoteState>('PUT', '/api/v1/remote', { on }),
  answerPair: (id: string, allow: boolean, code?: string) => call<RemoteState>('POST', `/api/v1/remote/pending/${id}`, { allow, code }),
  cloud: () => get<CloudState>('/api/v1/cloud'),
  linkCloud: () => call<CloudState>('POST', '/api/v1/cloud/link', {}),
  unlinkCloud: () => call<CloudState>('DELETE', '/api/v1/cloud'),
  renameCloud: (name: string) => call<CloudState>('PUT', '/api/v1/cloud/name', { name }),
  copy: () => get<CopyState>('/api/v1/cloud/copy'),
  setCopy: (on: boolean) => call<CopyState>('PUT', '/api/v1/cloud/copy', { on }),
  copyNow: () => call<CopyState>('POST', '/api/v1/cloud/copy/now', {}),
  copyCode: () => call<{ code: string }>('POST', '/api/v1/cloud/copy/code', {}),
  deleteCopies: () => call<CopyState>('DELETE', '/api/v1/cloud/copy'),
  copies: () => get<{ copies: CloudCopy[] }>('/api/v1/cloud/copies'),
  deleteCopy: (id: string) => call<CopyState>('DELETE', `/api/v1/cloud/copies/${id}`),
  restoreCopy: (id: string, code: string) => call<{ ok: boolean }>('POST', `/api/v1/cloud/copies/${id}/restore`, { code }),
  forgetRemote: (id: string) => call<RemoteState>('DELETE', `/api/v1/remote/devices/${id}`),
  askPair: () => call<Pair>('POST', '/api/v1/pair', {}),
  pairKey: (id: string, key: string) => call<Pair>('POST', `/api/v1/pair/${id}/key`, { key }),
  pairStatus: (id: string) => get<Pair>(`/api/v1/pair/${id}`),
  connectNetflix: () => call<NetflixStatus>('POST', '/api/v1/netflix/connect', {}),
  prime: () => get<PrimeStatus>('/api/v1/prime'),
  connectPrime: (pick = false) => call<PrimeStatus>('POST', '/api/v1/prime/connect', { pick }),
  confirmPrime: () => call<PrimeStatus>('POST', '/api/v1/prime/confirm', {}),
  ratings: () => get<Ratings>('/api/v1/ratings'),
  rate: (kind: string, tmdb: number, rating: number, title: string, year?: number) =>
    call<void>('PUT', `/api/v1/ratings/${kind}/${tmdb}`, { rating, title, year: year ?? 0 }),
  unrate: (kind: string, tmdb: number) => call<void>('DELETE', `/api/v1/ratings/${kind}/${tmdb}`),
  setSetting: (key: string, value: string) => call<void>('PUT', `/api/v1/settings/${encodeURIComponent(key)}`, { value }),
  importState: () => get<ImportState>('/api/v1/import'),
  startImport: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    const r = await fetch(rel('/api/v1/import'), { method: 'POST', body: fd })
    if (!r.ok) throw new Error((await r.text()).trim() || `import: ${r.status}`)
    return r.json() as Promise<{ source: string; rows: number }>
  },
  restoreBackup: async (file: File) => {
    const r = await fetch(rel('/api/v1/restore'), { method: 'POST', body: file, headers: { 'Content-Type': 'application/octet-stream' } })
    if (!r.ok) throw new Error((await r.text()).trim() || `restore: ${r.status}`)
  },
  removeImport: (source: string) => call<void>('DELETE', `/api/v1/import/${source}`),
  setProfile: (key: string, value: string) => call<void>('PUT', `/api/v1/settings/profile:${encodeURIComponent(key)}`, { value }),
}
