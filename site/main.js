// Small touches: sections fade in, the hero's episode plays and gets sent,
// and the search box types. Nothing here is needed to read the page.
const still = matchMedia('(prefers-reduced-motion: reduce)').matches

const io = new IntersectionObserver((entries) => {
  for (const e of entries) {
    if (!e.isIntersecting) continue
    e.target.classList.add('in')
    e.target.querySelectorAll('.typing').forEach(type)
    io.unobserve(e.target)
  }
}, { threshold: 0.18 })
document.querySelectorAll('.reveal').forEach((el) => io.observe(el))

// the hero: 31:12 of 46:00, ticking; past 80 % it is sent
const total = 46 * 60
let at = 31 * 60 + 12
const bar = document.getElementById('hero-progress')
const clock = document.getElementById('hero-time')
const sent = document.getElementById('hero-sent')
const fmt = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
function tick() {
  at = at >= total ? 31 * 60 + 12 : at + (still ? 0 : 9)
  bar.style.width = `${(at / total) * 100}%`
  clock.textContent = `${fmt(at)} / ${fmt(total)}`
  sent.classList.toggle('on', at / total >= 0.8 || still)
}
tick()
if (!still) setInterval(tick, 1000)

function type(el) {
  const text = el.dataset.text || ''
  if (still) { el.textContent = text; return }
  let i = 0
  const step = () => {
    el.textContent = text.slice(0, ++i)
    if (i < text.length) setTimeout(step, 90 + Math.random() * 80)
  }
  setTimeout(step, 400)
}
