import type { Quality } from './api'

/** One label of the picture or the sound. */
export interface Badge { text: string; what: string }

/** The picture and sound as labels, each thing on its own: 4K · UHD · HDR · Dolby Digital+ 5.1.
 * What only some look for (codec, exact size, bitrate) is in chips. */
export function badges(q?: Quality, sound = true): Badge[] {
  if (!q) return []
  return [
    { text: q.resolution, what: 'Resolution' },
    { text: q.grade, what: q.grade === 'UHD' ? 'Ultra high definition' : 'High definition' },
    { text: q.hdr, what: 'Dynamic range' },
    { text: sound ? q.audio?.split(' · ')[0] : undefined, what: 'Audio' },
  ].filter((b): b is Badge => !!b.text)
}

/** One label, and whether only who opens the details sees it. */
export interface Chip extends Badge { more?: boolean }

/** All that is known, in order: the picture (4K · UHD · 3840×2160 · HDR · HEVC),
 * then the sound (Dolby Digital+ · 5.1 · 640 kbps). Each only when it is known:
 * many apps say no channels, and few a bitrate. */
export function chips(q?: Quality): { picture: Chip[]; sound: Chip[] } {
  const known = (l: { text?: string; what: string; more?: boolean }[]) => l.filter((c): c is Chip => !!c.text)
  const [audio = '', rate] = q?.audio?.split(' · ') ?? []
  const [, name, ch] = /^(.+) (mono|stereo|\d+\.\d)$/.exec(audio) ?? [, audio, '']
  return {
    picture: known([
      { text: q?.resolution, what: 'Resolution' },
      { text: q?.grade, what: q?.grade === 'UHD' ? 'Ultra high definition' : 'High definition' },
      { text: q?.width && q.height ? `${q.width}×${q.height}` : '', what: 'Exact size, as decoded by the device', more: true },
      { text: q?.hdr, what: 'Dynamic range' },
      { text: q?.codec, what: 'Video codec', more: true },
    ]),
    sound: known([
      { text: name, what: 'Audio' },
      { text: ch && ch[0].toUpperCase() + ch.slice(1), what: 'Audio channels' },
      { text: rate, what: 'Audio bitrate', more: true },
    ]),
  }
}
