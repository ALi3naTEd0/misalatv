import type { Quality } from './api'

/** One label of the picture or the sound. */
export interface Badge { text: string; what: string }

/** The picture and sound as labels, each thing on its own: 4K · UHD · HDR · Dolby Digital+ 5.1.
 * What only some look for (codec, exact size, bitrate) is in details. */
export function badges(q?: Quality, sound = true): Badge[] {
  if (!q) return []
  return [
    { text: q.resolution, what: 'Resolution' },
    { text: q.grade, what: q.grade === 'UHD' ? 'Ultra high definition' : 'High definition' },
    { text: q.hdr, what: 'Dynamic range' },
    { text: sound ? q.audio?.split(' · ')[0] : undefined, what: 'Audio' },
  ].filter((b): b is Badge => !!b.text)
}

/** The same with the channels on their own: Dolby Digital+ · 5.1. Many apps do not say them: then there is none. */
export function chips(q?: Quality): Badge[] {
  return badges(q).flatMap(b => {
    const m = b.what === 'Audio' ? /^(.+) (mono|stereo|\d+\.\d)$/.exec(b.text) : null
    return m ? [{ ...b, text: m[1] }, { text: m[2][0].toUpperCase() + m[2].slice(1), what: 'Audio channels' }] : [b]
  })
}

/** The rest of what is known, for who wants it all: HEVC · 3840×2160 · 640 kbps. */
export function details(q?: Quality): Badge[] {
  if (!q) return []
  return [
    { text: q.codec, what: 'Video codec' },
    { text: q.width && q.height ? `${q.width}×${q.height}` : undefined, what: 'Exact size, as decoded by the device' },
    { text: q.audio?.split(' · ')[1], what: 'Audio bitrate' },
  ].filter((b): b is Badge => !!b.text)
}
