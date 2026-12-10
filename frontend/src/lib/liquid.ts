// Pointer effects of .liquid elements (index.css), with one listener each for the whole
// page instead of one per button: the light follows the pointer, and a press drops a
// ripple where it landed.

const still = window.matchMedia('(prefers-reduced-motion: reduce)')

function at(el: HTMLElement, e: PointerEvent) {
  const r = el.getBoundingClientRect()
  return { x: e.clientX - r.left, y: e.clientY - r.top, w: r.width, h: r.height }
}

document.addEventListener(
  'pointermove',
  (e) => {
    const el = (e.target as Element | null)?.closest?.<HTMLElement>('.liquid')
    if (!el) return
    const p = at(el, e)
    el.style.setProperty('--mx', `${p.x}px`)
    el.style.setProperty('--my', `${p.y}px`)
  },
  { passive: true },
)

document.addEventListener(
  'pointerdown',
  (e) => {
    if (e.button !== 0 || still.matches) return
    const el = (e.target as Element | null)?.closest?.<HTMLElement>('.liquid')
    if (!el || (el as HTMLButtonElement).disabled) return
    const p = at(el, e)
    // Large enough to reach the farthest corner from where the press landed.
    const size = 2 * Math.hypot(Math.max(p.x, p.w - p.x), Math.max(p.y, p.h - p.y))
    const drop = document.createElement('span')
    drop.className = 'liquid-ripple'
    drop.style.cssText = `left:${p.x - size / 2}px;top:${p.y - size / 2}px;width:${size}px;height:${size}px`
    el.appendChild(drop)
    drop.addEventListener('animationend', () => drop.remove(), { once: true })
  },
  { passive: true },
)
