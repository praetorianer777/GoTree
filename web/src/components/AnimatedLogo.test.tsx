/// <reference types="node" />
import { readFileSync } from 'node:fs'
import { render } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { AnimatedLogo } from './AnimatedLogo'

// Read from disk because the test setup turns CSS imports into empty modules.
const css = readFileSync(`${import.meta.dirname}/AnimatedLogo.css`, 'utf8')

describe('AnimatedLogo', () => {
  it('is a decorative inline svg with the wordmark in the full variant', () => {
    const { container } = render(<AnimatedLogo className="w-40" />)
    const svg = container.querySelector('svg')
    expect(svg).toHaveAttribute('aria-hidden', 'true')
    expect(svg).toHaveAttribute('focusable', 'false')
    expect(svg).toHaveClass('gt-logo', 'w-40')
    expect(svg?.querySelector('title')).toBeNull()
    expect(svg?.querySelector('.gt-wordmark')).not.toBeNull()
    expect(svg?.querySelector('.gt-gopher')).not.toBeNull()
    expect(svg?.querySelectorAll('.gt-portrait').length).toBeGreaterThan(5)
  })

  it('leaves out the wordmark in the mark variant and lightens it on dark', () => {
    const { container } = render(
      <>
        <AnimatedLogo variant="mark" />
        <AnimatedLogo onDark />
      </>,
    )
    const [mark, dark] = container.querySelectorAll('svg')
    expect(mark?.querySelector('.gt-wordmark')).toBeNull()
    expect(mark?.getAttribute('viewBox')?.split(' ').slice(2)).toEqual(['470', '470'])
    expect(dark?.querySelector('.gt-wordmark path')).toHaveAttribute('fill', '#7CC4DC')
  })

  it('gives every instance its own gradient and clip ids', () => {
    const { container } = render(
      <>
        <AnimatedLogo />
        <AnimatedLogo />
      </>,
    )
    const ids = [...container.querySelectorAll('[id]')].map((el) => el.id)
    expect(new Set(ids).size).toBe(ids.length)
    for (const svg of container.querySelectorAll('svg')) {
      const clip = svg.querySelector('clipPath')
      expect(svg.querySelector('.gt-gopher')).toHaveAttribute('clip-path', `url(#${clip?.id})`)
    }
  })

  it('hides the peeking gopher behind the whole tree and puts the paws in front of it', () => {
    const { container } = render(<AnimatedLogo />)
    const order = [...container.querySelectorAll('svg > g')].map((g) => g.getAttribute('class'))
    expect(order.indexOf('gt-gopher')).toBeGreaterThan(-1)
    expect(order.indexOf('gt-gopher')).toBeLessThan(order.indexOf('gt-canopy'))
    expect(order.indexOf('gt-gopher')).toBeLessThan(order.indexOf('gt-trunk'))
    expect(order.indexOf('gt-gopher-paws')).toBeGreaterThan(order.indexOf('gt-trunk'))
    for (const part of container.querySelectorAll('.gt-br, .gt-node, .gt-portrait')) {
      expect((part as SVGElement).style.getPropertyValue('--t')).not.toBe('')
    }
  })

  it('animates only when reduced motion is not requested', () => {
    const outside = css.replace(/@media \(prefers-reduced-motion: no-preference\) \{[\s\S]*?\n\}/, '')
    expect(outside).not.toBe(css)
    expect(outside).not.toMatch(/animation\s*:/)
    expect(outside).not.toMatch(/stroke-dasharray/)
  })
})
