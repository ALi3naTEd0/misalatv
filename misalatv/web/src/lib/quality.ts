import type { Quality } from './api'

/** One label of the picture or the sound. */
export interface Badge { text: string; what: string }

/** The picture and sound as labels, each thing on its own: 4K · UHD · HDR · Dolby Digital+ 5.1.
 * The video codec stays out: it says nothing of how it looks (it is in the tooltip). */
export function badges(q?: Quality, sound = true): Badge[] {
  if (!q) return []
  return [
    { text: q.resolution, what: 'Resolution' },
    { text: q.grade, what: q.grade === 'UHD' ? 'Ultra high definition' : 'High definition' },
    { text: q.hdr, what: 'Dynamic range' },
    { text: sound ? q.audio?.split(' · ')[0] : undefined, what: 'Audio' },
  ].filter((b): b is Badge => !!b.text)
}
