import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'

/** The admin's password after e2e/bootstrap.setup.ts replaced the one from the environment. */
export const adminPassword = 'e2e correct horse'

export async function login(page: Page) {
  await page.goto('/')
  await page.getByLabel('Username').fill('admin')
  await page.getByLabel('Password').fill(adminPassword)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('navigation', { name: 'Main navigation' })).toBeVisible()
}

/** Picks a theme from the account menu in the header. */
export async function chooseTheme(page: Page, theme: 'System' | 'Light' | 'Dark') {
  await page.getByRole('button', { name: /account menu/ }).click()
  await page.getByRole('menuitemradio', { name: theme }).click()
}

/**
 * Content that is two-dimensional by nature and may be wider than a phone:
 * the tree canvas, the map, and anything the app marks with
 * `data-reflow-exempt` (a wide table inside its own overflow-x scroll box).
 * The reflow check skips these and everything inside them, never the page
 * around them.
 */
export const reflowExempt = ['.react-flow', '.leaflet-container', '[data-reflow-exempt]']

/** The widest a block of running text may be, in rem. */
export const maxMeasureRem = 60

/** The smallest font size for visible text, in CSS px. */
export const minFontPx = 14

/**
 * The only text allowed below `minFontPx`: credits and legal notices (the
 * `text-legal` size), the attributions of the map and graph libraries, and
 * the zoomable tree canvas, whose text is drawn at whatever size the user
 * zooms to. SVG text scales with its viewBox and is never checked.
 */
export const smallTextExempt = [
  '.text-legal',
  '.leaflet-control-attribution',
  '.react-flow__attribution',
  '.react-flow__viewport',
]

/** The smallest line height of a paragraph, relative to its font size. */
export const minParagraphLineHeight = 1.4

/**
 * Fails with every problem the UI checks find on the current page: axe with
 * its full default rule set, non-text contrast, the measure of running text,
 * the smallest font size, the line height of paragraphs, reflow at the
 * current width, and a visible focus indicator on every tab stop.
 */
export async function expectAccessible(page: Page) {
  const problems = [
    ...(await axeProblems(page)),
    ...(await nonTextContrastProblems(page)),
    ...(await measureProblems(page)),
    ...(await fontSizeProblems(page)),
    ...(await lineHeightProblems(page)),
    ...(await reflowProblems(page)),
    ...(await focusProblems(page)),
  ]
  expect(problems, problems.join('\n')).toEqual([])
}

/** A name that is unique per test run and project, since all share one database. */
export function unique(base: string, page: Page) {
  const viewport = page.viewportSize()?.width ?? 0
  return `${base}${viewport < 600 ? 'm' : 'd'}${Date.now().toString(36)}`
}

/** axe's default rules: WCAG A/AA plus best practices such as `region`. */
export async function axeProblems(page: Page) {
  const results = await new AxeBuilder({ page }).analyze()
  return results.violations.flatMap((v) =>
    v.nodes.map((n) => {
      const data = n.any.find((c) => c.id === 'color-contrast')?.data as
        | { contrastRatio?: number; fgColor?: string; bgColor?: string; expectedContrastRatio?: string }
        | undefined
      const measured = data?.contrastRatio
        ? ` (${data.contrastRatio}:1, ${data.fgColor} on ${data.bgColor}, needs ${data.expectedContrastRatio})`
        : ''
      return `axe ${v.id}: ${n.target.join(' ')}${measured}`
    }),
  )
}

/**
 * WCAG 1.4.11: icons drawn in currentColor, and the borders of inputs and
 * bordered buttons, need 3:1 against the background next to them. A control
 * whose own fill already stands out 3:1 needs no border. Links are left out:
 * their text identifies them, and the soft borders of link cards are decoration.
 */
export async function nonTextContrastProblems(page: Page) {
  await installUiTools(page)
  return page.evaluate(() => {
    const ui = window.__gtUi!
    const problems: string[] = []
    for (const svg of document.querySelectorAll('svg')) {
      if (!ui.visible(svg) || ui.inactive(svg)) continue
      const ink = ui.currentColorPaint(svg)
      const bg = ui.background(svg)
      if (!ink || !bg) continue
      const ratio = ui.contrast(ui.blend(ink, bg), bg)
      if (ratio < 3) problems.push(`icon contrast: ${ui.describe(svg)} ${ui.ratio(ratio)} (needs 3:1)`)
    }
    const controls = document.querySelectorAll<HTMLElement>(
      'input:not([type=hidden], [type=checkbox], [type=radio], [type=range], [type=color], [type=file]), select, textarea, button, [role=button]',
    )
    for (const el of controls) {
      if (!ui.visible(el) || ui.inactive(el)) continue
      const outer = el.parentElement && ui.background(el.parentElement)
      if (!outer) continue
      const style = getComputedStyle(el)
      const fill = ui.blend(ui.rgba(style.backgroundColor), outer)
      if (ui.contrast(fill, outer) >= 3) continue
      const field = el.matches('input, select, textarea')
      const border = ui.borderColor(style, !field)
      if (!border) {
        if (field) problems.push(`control boundary: ${ui.describe(el)} has neither a border nor a fill that stands out`)
        continue
      }
      const ratio = ui.contrast(ui.blend(border, outer), outer)
      if (ratio < 3) problems.push(`control border contrast: ${ui.describe(el)} ${ui.ratio(ratio)} (needs 3:1)`)
    }
    return problems
  })
}

/**
 * Running text is at most 60rem wide: paragraphs, block quotes and list items
 * that hold text of their own (not those that only wrap a link, a card or a
 * row of controls). The story, note and description bodies are paragraphs.
 */
export async function measureProblems(page: Page) {
  await installUiTools(page)
  return page.evaluate((maxRem) => {
    const ui = window.__gtUi!
    const max = maxRem * parseFloat(getComputedStyle(document.documentElement).fontSize)
    const problems: string[] = []
    for (const el of document.querySelectorAll<HTMLElement>('p, blockquote, li')) {
      if (!ui.visible(el)) continue
      if (
        el.tagName === 'LI' &&
        ![...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim())
      )
        continue
      const width = el.getBoundingClientRect().width
      if (width > max + 0.5)
        problems.push(`measure: ${ui.describe(el)} is ${Math.round(width)}px wide (max ${max}px = ${maxRem}rem)`)
    }
    return problems
  }, maxMeasureRem)
}

/**
 * Visible text is at least `minFontPx`, apart from `smallTextExempt`. An
 * element is checked when it holds text of its own, not only through its
 * children.
 */
export async function fontSizeProblems(page: Page) {
  await installUiTools(page)
  return page.evaluate(
    ({ minPx, exempt }) => {
      const ui = window.__gtUi!
      const exemptSelector = exempt.join(', ')
      const problems: string[] = []
      for (const el of document.body.querySelectorAll<HTMLElement>('*')) {
        if (el.closest('svg') || el.closest(exemptSelector) || !ui.visible(el)) continue
        if (![...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.trim())) continue
        const size = parseFloat(getComputedStyle(el).fontSize)
        if (size < minPx - 0.01) problems.push(`font size: ${ui.describe(el)} is ${size}px (min ${minPx}px)`)
      }
      return problems
    },
    { minPx: minFontPx, exempt: smallTextExempt },
  )
}

/**
 * Paragraphs have a line height of at least `minParagraphLineHeight` times
 * their font size; "normal" counts as 1.2, about what browsers use.
 */
export async function lineHeightProblems(page: Page) {
  await installUiTools(page)
  return page.evaluate((min) => {
    const ui = window.__gtUi!
    const problems: string[] = []
    for (const el of document.querySelectorAll<HTMLElement>('p')) {
      if (!ui.visible(el) || !el.textContent!.trim()) continue
      const style = getComputedStyle(el)
      const size = parseFloat(style.fontSize)
      const ratio = style.lineHeight === 'normal' ? 1.2 : parseFloat(style.lineHeight) / size
      if (ratio < min - 0.005)
        problems.push(`line height: ${ui.describe(el)} is ${ratio.toFixed(2)} (min ${min})`)
    }
    return problems
  }, minParagraphLineHeight)
}

/**
 * WCAG 1.4.10: nothing scrolls sideways and nothing sticks out of the
 * viewport, apart from what lies inside the containers in `reflowExempt`.
 * Content clipped by an ancestor (truncated text) does not stick out.
 */
export async function reflowProblems(page: Page) {
  await installUiTools(page)
  return page.evaluate((exempt) => {
    const ui = window.__gtUi!
    const exemptSelector = exempt.join(', ')
    const root = document.documentElement
    const width = root.clientWidth
    const problems: string[] = []
    if (root.scrollWidth > width)
      problems.push(`reflow: the page is ${root.scrollWidth}px wide in a ${width}px viewport`)
    const reported: Element[] = []
    for (const el of document.body.querySelectorAll<HTMLElement>('*')) {
      if (el.parentElement?.closest(exemptSelector) || !ui.visible(el)) continue
      if (reported.some((r) => r.contains(el))) continue
      const style = getComputedStyle(el)
      if (/auto|scroll/.test(style.overflowX) && el.scrollWidth > el.clientWidth + 1 && !el.matches(exemptSelector)) {
        problems.push(
          `reflow: ${ui.describe(el)} scrolls sideways (${el.scrollWidth}px content in ${el.clientWidth}px)`,
        )
        reported.push(el)
        continue
      }
      const rect = el.getBoundingClientRect()
      if (rect.right <= width + 1 && rect.left >= -1) continue
      if (ui.clippedByAncestor(el)) continue
      problems.push(
        `reflow: ${ui.describe(el)} spans ${Math.round(rect.left)}px to ${Math.round(rect.right)}px in a ${width}px viewport`,
      )
      reported.push(el)
    }
    return problems
  }, reflowExempt)
}

/**
 * WCAG 2.4.7: tabs through the page and checks that every element that takes
 * focus looks different from its unfocused self, by an outline, a ring, a
 * border or a fill with 3:1 against what it replaces. A visually hidden
 * control (a styled file input) may show focus on its label or neighbour.
 * Focus and scroll position are restored afterwards.
 */
export async function focusProblems(page: Page, maxStops = 150) {
  await installUiTools(page)
  await page.evaluate(() => window.__gtUi!.startFocusWalk())
  const problems: string[] = []
  let bodyHits = 0
  try {
    for (let i = 0; i < maxStops; i++) {
      await page.keyboard.press('Tab')
      const step = await page.evaluate(() => window.__gtUi!.focusStep())
      problems.push(...step.problems)
      if (step.done) break
      if (step.body && ++bodyHits > 1) break
    }
  } finally {
    await page.evaluate(() => window.__gtUi!.endFocusWalk())
  }
  return problems
}

type Rgba = [number, number, number, number]

interface Snapshot {
  visible: boolean
  outline: string
  outlineColor: Rgba
  outlineVisible: boolean
  shadow: string
  shadowColors: Rgba[]
  border: Rgba | null
  fill: Rgba
}

interface UiTools {
  rgba(css: string): Rgba
  blend(top: Rgba, bottom: Rgba): Rgba
  contrast(a: Rgba, b: Rgba): number
  ratio(r: number): string
  background(el: Element): Rgba | null
  borderColor(style: CSSStyleDeclaration, allAround?: boolean): Rgba | null
  currentColorPaint(svg: SVGSVGElement): Rgba | null
  visible(el: Element): boolean
  inactive(el: Element): boolean
  clippedByAncestor(el: Element): boolean
  describe(el: Element): string
  startFocusWalk(): void
  focusStep(): { problems: string[]; done: boolean; body: boolean }
  endFocusWalk(): void
}

declare global {
  interface Window {
    __gtUi?: UiTools
  }
}

/** Puts the colour and geometry helpers the checks share on `window.__gtUi`. */
async function installUiTools(page: Page) {
  await page.evaluate(() => {
    if (window.__gtUi) return
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 1
    const ctx = canvas.getContext('2d', { willReadFrequently: true })!

    // The canvas converts any CSS colour (Tailwind's oklch included) to sRGB.
    const rgba = (css: string): Rgba => {
      ctx.clearRect(0, 0, 1, 1)
      ctx.fillStyle = 'transparent'
      ctx.fillStyle = css
      ctx.fillRect(0, 0, 1, 1)
      const d = ctx.getImageData(0, 0, 1, 1).data
      return [d[0], d[1], d[2], d[3] / 255]
    }
    const blend = (top: Rgba, bottom: Rgba): Rgba => {
      const a = top[3]
      return [0, 1, 2].map((i) => top[i] * a + bottom[i] * (1 - a)).concat(1) as Rgba
    }
    const luminance = (c: Rgba) => {
      const [r, g, b] = c.slice(0, 3).map((v) => {
        const s = v / 255
        return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
      })
      return 0.2126 * r + 0.7152 * g + 0.0722 * b
    }
    const contrast = (a: Rgba, b: Rgba) => {
      const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x)
      return (hi + 0.05) / (lo + 0.05)
    }
    const ratio = (r: number) => `${r.toFixed(2)}:1`

    // Composites the background colours from the element up to the first
    // opaque one. A background image, or a photo the element is laid over,
    // makes it unmeasurable.
    const background = (el: Element): Rgba | null => {
      const box = el.getBoundingClientRect()
      const overlaps = (other: Element) => {
        const r = other.getBoundingClientRect()
        return r.left < box.right && r.right > box.left && r.top < box.bottom && r.bottom > box.top
      }
      const layers: Rgba[] = []
      for (let node: Element | null = el; node; node = node.parentElement) {
        const style = getComputedStyle(node)
        if (style.backgroundImage !== 'none') return null
        if ([...node.children].some((c) => c.matches('img, video, canvas, picture') && !c.contains(el) && overlaps(c))) return null
        const c = rgba(style.backgroundColor)
        if (c[3] > 0) layers.push(c)
        if (c[3] >= 1) break
      }
      let result: Rgba = document.documentElement.classList.contains('dark') ? [0, 0, 0, 1] : [255, 255, 255, 1]
      for (const layer of layers.reverse()) result = blend(layer, result)
      return result
    }

    // A button's border on one side only is a divider, not its boundary.
    const borderColor = (style: CSSStyleDeclaration, allAround = false): Rgba | null => {
      const sides = ['top', 'right', 'bottom', 'left'].flatMap((side) => {
        const width = parseFloat(style.getPropertyValue(`border-${side}-width`))
        const kind = style.getPropertyValue(`border-${side}-style`)
        const color = rgba(style.getPropertyValue(`border-${side}-color`))
        return width >= 1 && kind !== 'none' && kind !== 'hidden' && color[3] > 0 ? [color] : []
      })
      return sides.length === 4 || (sides.length && !allAround) ? sides[0] : null
    }

    const currentColorPaint = (svg: SVGSVGElement): Rgba | null => {
      const ink = getComputedStyle(svg).color
      for (const shape of svg.querySelectorAll('path, circle, rect, line, polyline, polygon, ellipse')) {
        const style = getComputedStyle(shape)
        for (const paint of [style.stroke, style.fill]) {
          if (paint !== 'none' && paint === ink && rgba(paint)[3] > 0) return rgba(paint)
        }
      }
      return null
    }

    const visible = (el: Element) => {
      const rect = el.getBoundingClientRect()
      if (rect.width < 2 || rect.height < 2) return false
      const style = getComputedStyle(el)
      return style.visibility !== 'hidden' && el.checkVisibility({ opacityProperty: true })
    }
    const inactive = (el: Element) => !!el.closest(':disabled, [aria-disabled=true], [inert]')

    const clippedByAncestor = (el: Element) => {
      for (let node = el.parentElement; node && node !== document.body; node = node.parentElement) {
        const style = getComputedStyle(node)
        if (style.overflowX !== 'visible' || /paint|strict|content/.test(style.contain)) return true
      }
      return false
    }

    const describe = (el: Element): string => {
      if (el instanceof SVGElement && el.parentElement) return `svg in ${describe(el.parentElement)}`
      const tag = el.tagName.toLowerCase()
      const id = el.id ? `#${el.id}` : ''
      const label = el.getAttribute('aria-label') ?? el.getAttribute('placeholder') ?? el.getAttribute('name')
      const text = (label ?? (el as HTMLElement).innerText ?? el.textContent ?? '').trim().replace(/\s+/g, ' ')
      return `${tag}${id}${text ? ` "${text.length > 40 ? `${text.slice(0, 40)}…` : text}"` : ''}`
    }

    const snapshot = (el: Element): Snapshot => {
      const style = getComputedStyle(el)
      const shadowColors = (style.boxShadow.match(/(?:rgba?|oklch|oklab|lab|lch|hsla?|color)\([^)]*\)/g) ?? [])
        .map(rgba)
        .filter((c) => c[3] > 0)
      return {
        visible: visible(el),
        outline: `${style.outlineStyle} ${style.outlineWidth} ${style.outlineColor} ${style.outlineOffset}`,
        outlineColor: rgba(style.outlineColor),
        outlineVisible:
          style.outlineStyle !== 'none' && parseFloat(style.outlineWidth) > 0 && rgba(style.outlineColor)[3] > 0,
        shadow: style.boxShadow,
        shadowColors,
        border: borderColor(style),
        fill: rgba(style.backgroundColor),
      }
    }

    // Returns 0 when the two states look the same, Infinity when they differ
    // but the contrast cannot be measured, and the best contrast otherwise.
    const indicator = (el: Element, on: Snapshot, off: Snapshot) => {
      const outer = (el.parentElement && background(el.parentElement)) ?? null
      const ratios: number[] = []
      if (on.outlineVisible && on.outline !== off.outline) {
        ratios.push(outer ? contrast(blend(on.outlineColor, outer), outer) : Infinity)
      }
      if (on.shadow !== off.shadow && on.shadowColors.length) {
        ratios.push(outer ? Math.max(...on.shadowColors.map((c) => contrast(blend(c, outer), outer))) : Infinity)
      }
      if (on.border && off.border && on.border.join() !== off.border.join()) {
        const base = outer ?? [255, 255, 255, 1]
        ratios.push(contrast(blend(on.border, base), blend(off.border, base)))
      }
      if (on.fill.join() !== off.fill.join()) {
        const base = outer ?? [255, 255, 255, 1]
        ratios.push(contrast(blend(on.fill, base), blend(off.fill, base)))
      }
      return ratios.length ? Math.max(...ratios) : 0
    }

    interface Pending {
      el: Element
      candidates: { el: Element; on: Snapshot }[]
    }
    let pending: Pending | null = null
    let seen = new WeakSet<Element>()
    let restore: { focus: Element | null; x: number; y: number } | null = null

    // A focused element too small to see shows its focus elsewhere: on a
    // label, the next sibling (peer-focus) or the parent (focus-within).
    const candidatesOf = (el: Element) => {
      const list: Element[] = [el]
      const labels = (el as HTMLInputElement).labels
      if (labels) list.push(...labels)
      if (el.nextElementSibling) list.push(el.nextElementSibling)
      if (el.parentElement) list.push(el.parentElement)
      return list
    }

    const judge = (p: Pending): string[] => {
      if (!p.el.isConnected) return []
      let best = 0
      for (const { el, on } of p.candidates) {
        if (!el.isConnected || !on.visible) continue
        // Shown only while focused, like a skip link.
        if (!visible(el)) best = Infinity
        else best = Math.max(best, indicator(el, on, snapshot(el)))
      }
      if (best === 0) return [`focus visible: ${describe(p.el)} looks the same focused and unfocused`]
      if (best < 3) return [`focus visible: ${describe(p.el)} indicator contrast ${ratio(best)} (needs 3:1)`]
      return []
    }

    window.__gtUi = {
      rgba,
      blend,
      contrast,
      ratio,
      background,
      borderColor,
      currentColorPaint,
      visible,
      inactive,
      clippedByAncestor,
      describe,
      startFocusWalk() {
        restore = { focus: document.activeElement, x: window.scrollX, y: window.scrollY }
        pending = null
        seen = new WeakSet()
      },
      focusStep() {
        // Both the old and the new focus would otherwise be measured halfway.
        for (const animation of document.getAnimations()) if (animation instanceof CSSTransition) animation.finish()
        const el = document.activeElement
        // Tab moves between the parts of a date input without leaving it.
        if (pending && el === pending.el) return { problems: [], done: false, body: false }
        const problems = pending ? judge(pending) : []
        pending = null
        if (!el || el === document.body || el === document.documentElement) return { problems, done: false, body: true }
        if (seen.has(el)) return { problems, done: true, body: false }
        seen.add(el)
        if (el.tagName === 'IFRAME') return { problems, done: false, body: false }
        pending = { el, candidates: candidatesOf(el).map((c) => ({ el: c, on: snapshot(c) })) }
        return { problems, done: false, body: false }
      },
      endFocusWalk() {
        if (restore?.focus instanceof HTMLElement && restore.focus !== document.body)
          restore.focus.focus({ preventScroll: true })
        else (document.activeElement as HTMLElement | null)?.blur()
        if (restore) window.scrollTo(restore.x, restore.y)
        restore = null
      },
    }
  })
}
