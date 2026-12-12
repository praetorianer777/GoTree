import type { ReactNode } from 'react'

/**
 * Renders the Markdown of a story as React elements: headings, paragraphs,
 * lists, quotes, bold, italics, code and links. It never produces HTML
 * from the text, so stories arriving through the API cannot inject markup;
 * links are kept only for http(s) and mailto addresses.
 */
export function Markdown({ text }: { text: string }) {
  return <div className="space-y-3 leading-relaxed">{blocks(text)}</div>
}

interface Line {
  id: number
  text: string
}

type Block = { id: number } & (
  | { kind: 'heading'; level: number; text: string }
  | { kind: 'list'; ordered: boolean; items: Line[] }
  | { kind: 'quote'; lines: Line[] }
  | { kind: 'paragraph'; lines: Line[] }
)

function parseBlocks(text: string): Block[] {
  const out: Block[] = []
  const lines = text.replace(/\r\n?/g, '\n').split('\n')
  const at = (n: number): Line => ({ id: n, text: lines[n] ?? '' })
  const bullet = /^\s*[-*+]\s+/
  const number = /^\s*\d+[.)]\s+/
  const quote = /^\s*>/
  let i = 0
  while (i < lines.length) {
    const id = i
    const line = lines[i] ?? ''
    if (line.trim() === '') {
      i++
      continue
    }
    const heading = /^(#{1,6})\s+(.*)$/.exec(line)
    if (heading) {
      out.push({ id, kind: 'heading', level: heading[1]?.length ?? 1, text: heading[2] ?? '' })
      i++
      continue
    }
    if (bullet.test(line) || number.test(line)) {
      const ordered = number.test(line)
      const marker = ordered ? number : bullet
      const items: Line[] = []
      while (i < lines.length && marker.test(lines[i] ?? '')) {
        items.push({ id: i, text: at(i).text.replace(marker, '') })
        i++
      }
      out.push({ id, kind: 'list', ordered, items })
      continue
    }
    if (quote.test(line)) {
      const quoted: Line[] = []
      while (i < lines.length && quote.test(lines[i] ?? '')) {
        quoted.push({ id: i, text: at(i).text.replace(/^\s*>\s?/, '') })
        i++
      }
      out.push({ id, kind: 'quote', lines: quoted })
      continue
    }
    const para: Line[] = []
    while (i < lines.length) {
      const l = lines[i] ?? ''
      if (l.trim() === '' || /^#{1,6}\s/.test(l) || quote.test(l) || bullet.test(l) || number.test(l)) break
      para.push(at(i))
      i++
    }
    out.push({ id, kind: 'paragraph', lines: para })
  }
  return out
}

function block(b: Block): ReactNode {
  if (b.kind === 'heading') {
    // The text follows the story's h1 directly, so its headings start at h2.
    const Tag = b.level <= 1 ? 'h2' : 'h3'
    return (
      <Tag key={b.id} className="text-lg font-semibold">
        {inline(b.text)}
      </Tag>
    )
  }
  if (b.kind === 'list') {
    const Tag = b.ordered ? 'ol' : 'ul'
    return (
      <Tag key={b.id} className={`space-y-1 pl-6 ${b.ordered ? 'list-decimal' : 'list-disc'}`}>
        {b.items.map((item) => (
          <li key={item.id}>{inline(item.text)}</li>
        ))}
      </Tag>
    )
  }
  if (b.kind === 'quote') {
    return (
      <blockquote key={b.id} className="border-l-4 border-slate-300 pl-4 italic dark:border-slate-700">
        {joinLines(b.lines)}
      </blockquote>
    )
  }
  return <p key={b.id}>{joinLines(b.lines)}</p>
}

function blocks(text: string): ReactNode[] {
  return parseBlocks(text).map(block)
}

function joinLines(ls: Line[]): ReactNode[] {
  return ls.map((l, i) => (
    <span key={l.id}>
      {i > 0 && <br />}
      {inline(l.text)}
    </span>
  ))
}

const inlinePattern = /(\*\*|__)(.+?)\1|(\*|_)(.+?)\3|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)/

function safeHref(url: string): string | null {
  return /^(https?:\/\/|mailto:)/i.test(url) ? url : null
}

function inline(text: string): ReactNode {
  const out: ReactNode[] = []
  let rest = text
  let key = 0
  while (rest) {
    const m = inlinePattern.exec(rest)
    if (!m) {
      out.push(rest)
      break
    }
    if (m.index > 0) out.push(rest.slice(0, m.index))
    const [whole, , strong, , em, code, label, url] = m
    if (strong !== undefined) out.push(<strong key={key++}>{inline(strong)}</strong>)
    else if (em !== undefined) out.push(<em key={key++}>{inline(em)}</em>)
    else if (code !== undefined)
      out.push(
        <code key={key++} className="rounded bg-slate-100 px-1 dark:bg-slate-800">
          {code}
        </code>,
      )
    else if (label !== undefined) {
      const href = safeHref(url ?? '')
      out.push(
        href ? (
          <a
            key={key++}
            href={href}
            rel="noopener noreferrer nofollow"
            className="text-brand-700 underline dark:text-brand-100"
          >
            {inline(label)}
          </a>
        ) : (
          label
        ),
      )
    }
    rest = rest.slice(m.index + whole.length)
  }
  return out.length === 1 ? out[0] : out
}
