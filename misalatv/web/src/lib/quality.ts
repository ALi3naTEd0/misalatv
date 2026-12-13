import type { Quality } from './api'

/** One label of the picture or the sound. */
export interface Badge { text: string; what: string }

/** The picture and sound as labels, each thing on its own: 4K · UHD · HDR10 · HEVC · Dolby Digital+ 5.1. */
export function badges(q?: Quality, sound = true): Badge[] {
  if (!q) return []
  return [
    { text: q.resolution, what: 'Resolution' },
    { text: q.grade, what: q.grade === 'UHD' ? 'Ultra high definition' : 'High definition' },
    { text: q.hdr, what: 'Dynamic range' },
    { text: q.codec, what: 'Video codec' },
    { text: sound ? q.audio?.split(' · ')[0] : undefined, what: 'Audio' },
  ].filter((b): b is Badge => !!b.text)
}
