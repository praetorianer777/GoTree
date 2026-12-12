import { type CSSProperties, useId } from 'react'
import './AnimatedLogo.css'

const THEME = {
  light: { wood: ['#1F6F96',  '#2683A6',  '#2BA08A'], go: '#16627A', tree: '#2A9D8F', tagline: '#5C6670' },
  dark: { wood: ['#2A86B4',  '#2E97B8',  '#35B39A'], go: '#7CC4DC', tree: '#5CCBB9', tagline: '#B9C8C2' },
}

/** Start time of a part's entrance, in seconds after the logo is mounted. */
const t = (seconds: number) => ({ '--t': seconds }) as CSSProperties

/**
 * The GoTree logo, drawn inline so it can grow in: the trunk rises, the branches
 * draw out and the portraits pop in, the gopher peeks out from behind the trunk
 * and settles into a hug, then only the occasional blink and a gentle sway
 * remain. Purely decorative, so the app name must be given in text nearby. With
 * `prefers-reduced-motion` it shows the final frame.
 *
 * Mirrors assets/logo-mark.svg, assets/logo.svg and assets/logo-on-dark.svg;
 * change them together.
 */
export function AnimatedLogo({
  variant = 'full',
  onDark = false,
  className,
}: {
  variant?: 'mark' | 'full'
  onDark?: boolean
  className?: string
}) {
  // Per-instance ids: with fixed ids, a copy inside a display:none container
  // would take the gradients and clip path of every other copy with it.
  const prefix = `gt${useId().replace(/[^a-zA-Z0-9]/g, '')}-`
  const id = (name: string) => prefix + name
  const url = (name: string) => `url(#${prefix}${name})`
  const colours = onDark ? THEME.dark : THEME.light
  const wood = colours.wood
  const full = variant === 'full'

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox={full ? '-10 6 500 626' : '2 10 470 470'}
      className={`gt-logo${className ? ` ${className}` : ''}`}
      aria-hidden="true"
      focusable="false"
      data-variant={variant}
    >
      <defs>
        <linearGradient id={id('wood')} gradientUnits="userSpaceOnUse" x1="40" y1="0" x2="440" y2="0">
          <stop offset="0" stopColor={wood[0]} />
          <stop offset="0.5" stopColor={wood[1]} />
          <stop offset="1" stopColor={wood[2]} />
        </linearGradient>
        <clipPath id={id('hide')}>
          <path d="M0 0H244C238 120 236 300 246 480H0Z" />
        </clipPath>
        <symbol id={id('face-b')} viewBox="-22 -22 44 44">
          <circle r="20" fill="#2477A0" />
          <circle r="16" fill="#8DD3EC" />
          <circle cx="-11" cy="-12" r="4.5" fill="#8DD3EC" stroke="#1B4D6E" strokeWidth="1.5" />
          <circle cx="11" cy="-12" r="4.5" fill="#8DD3EC" stroke="#1B4D6E" strokeWidth="1.5" />
          <path d="M-14 4c0-12 5-17 14-17s14 5 14 17c0 8-6 12-14 12s-14-4-14-12z" fill="#8DD3EC" />
          <path d="M-7 15a7 6 0 0 1 14 0z" fill="#fff" />
          <g className="gt-face-eyes">
            <circle cx="-6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
            <circle cx="6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
            <circle cx="-5" cy="-3" r="2" fill="#1B4D6E" />
            <circle cx="7" cy="-3" r="2" fill="#1B4D6E" />
          </g>
          <ellipse cy="4" rx="3" ry="2" fill="#1B4D6E" />
          <rect x="-1.8" y="5.5" width="3.6" height="3.5" rx="0.8" fill="#fff" />
        </symbol>
        <symbol id={id('face-s')} viewBox="-22 -22 44 44">
          <circle r="20" fill="#2A9D8F" />
          <circle r="16" fill="#D8BFA0" />
          <circle cx="-11" cy="-12" r="4.5" fill="#D8BFA0" stroke="#1B4D6E" strokeWidth="1.5" />
          <circle cx="11" cy="-12" r="4.5" fill="#D8BFA0" stroke="#1B4D6E" strokeWidth="1.5" />
          <path d="M-14 4c0-12 5-17 14-17s14 5 14 17c0 8-6 12-14 12s-14-4-14-12z" fill="#D8BFA0" />
          <g className="gt-face-eyes">
            <circle cx="-6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
            <circle cx="6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
            <circle cx="-5" cy="-3" r="2" fill="#1B4D6E" />
            <circle cx="7" cy="-3" r="2" fill="#1B4D6E" />
          </g>
          <ellipse cy="4" rx="3" ry="2" fill="#1B4D6E" />
          <rect x="-1.8" y="5.5" width="3.6" height="3.5" rx="0.8" fill="#fff" />
        </symbol>
      </defs>
      <g className="gt-canopy">
        <g fill="none" stroke={url('wood')} strokeLinecap="round" className="gt-branches">
          <path d="M230 272Q210 236 180 204" strokeWidth="22" pathLength="1" className="gt-br" style={t(0.6)} />
          <path d="M262 270Q284 230 298 184" strokeWidth="22" pathLength="1" className="gt-br" style={t(0.6)} />
          <path d="M246 266Q238 214 222 166" strokeWidth="20" pathLength="1" className="gt-br" style={t(0.6)} />
          <path d="M264 300Q300 252 346 228" strokeWidth="18" pathLength="1" className="gt-br" style={t(0.6)} />
          <path d="M268 322Q344 282 416 272" strokeWidth="13" pathLength="1" className="gt-br" style={t(0.6)} />
          <path d="M180 204Q150 190 118 200" strokeWidth="13" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M180 204Q166 172 164 142" strokeWidth="13" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M298 184Q314 154 320 124" strokeWidth="13" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M222 166Q206 134 204 100" strokeWidth="12" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M346 228Q368 192 370 150" strokeWidth="10" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M293.6 197.7Q284 136 290 98" strokeWidth="9" pathLength="1" className="gt-br" style={t(0.9)} />
          <path d="M346 228Q390 214 432 214" strokeWidth="9" pathLength="1" className="gt-br" style={t(1)} />
          <path d="M283.8 224.2Q278 172 264 154" strokeWidth="8" pathLength="1" className="gt-br" style={t(0.8)} />
          <path d="M298.4 261.7Q302 252 300 238" strokeWidth="8" pathLength="1" className="gt-br" style={t(0.7)} />
          <path d="M343 289.5Q350 306 372 318" strokeWidth="8" pathLength="1" className="gt-br" style={t(0.8)} />
          <path d="M226.6 180.5Q246 140 252 116" strokeWidth="7" pathLength="1" className="gt-br" style={t(0.9)} />
          <path d="M336.9 233Q344 214 336 204" strokeWidth="6" pathLength="1" className="gt-br" style={t(0.9)} />
          <path d="M164 142Q154 128 150 120" strokeWidth="9" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M320 124Q322 92 336 62" strokeWidth="9" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M118 200Q84 184 46 192" strokeWidth="8" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M204 100Q210 62 240 38" strokeWidth="8" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M204 100Q176 66 146 56" strokeWidth="8" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M320 124Q350 96 388 94" strokeWidth="8" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M118 200Q94 160 64 142" strokeWidth="7" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M146.4 195.9Q104 226 70 240" strokeWidth="7" pathLength="1" className="gt-br" style={t(1.2)} />
          <path d="M167.5 166.3Q126 106 94 100" strokeWidth="7" pathLength="1" className="gt-br" style={t(1.2)} />
          <path d="M320 124Q290 84 284 44" strokeWidth="6" pathLength="1" className="gt-br" style={t(1.4)} />
          <path d="M358.9 202.1Q396 182 414 172" strokeWidth="6" pathLength="1" className="gt-br" style={t(1.1)} />
          <path d="M173.8 188.1Q140 170 124 160" strokeWidth="5" pathLength="1" className="gt-br" style={t(1.1)} />
          <path d="M206.5 120.2Q194 66 188 36" strokeWidth="5" pathLength="1" className="gt-br" style={t(1.3)} />
          <path d="M369.5 96.6Q402 108 422 134" strokeWidth="6" pathLength="1" className="gt-br" style={t(1.7)} />
        </g>
        <g fill={url('wood')} className="gt-nodes">
          <circle cx="252" cy="116" r="12" className="gt-node" style={t(1.2)} />
          <circle cx="336" cy="204" r="9" className="gt-node" style={t(1.2)} />
          <circle cx="124" cy="160" r="9" className="gt-node" style={t(1.4)} />
          <circle cx="414" cy="172" r="11" className="gt-node" style={t(1.4)} />
          <circle cx="70" cy="240" r="14" className="gt-node" style={t(1.5)} />
          <circle cx="188" cy="36" r="9" className="gt-node" style={t(1.6)} />
          <circle cx="146" cy="56" r="17" className="gt-node" style={t(1.7)} />
          <circle cx="64" cy="142" r="12" className="gt-node" style={t(1.7)} />
          <circle cx="284" cy="44" r="11" className="gt-node" style={t(1.7)} />
          <circle cx="422" cy="134" r="14" className="gt-node" style={t(2)} />
        </g>
        <g className="gt-portraits">
          <g transform="translate(416 272)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(0.9)} />
          </g>
          <g transform="translate(300 238)">
            <use href={`#${id('face-b')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.1)} />
          </g>
          <g transform="translate(372 318)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.1)} />
          </g>
          <g transform="translate(264 154)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.1)} />
          </g>
          <g transform="translate(290 98)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.2)} />
          </g>
          <g transform="translate(370 150)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.3)} />
          </g>
          <g transform="translate(432 214)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.3)} />
          </g>
          <g transform="translate(94 100)">
            <use href={`#${id('face-b')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.5)} />
          </g>
          <g transform="translate(150 120)">
            <use href={`#${id('face-b')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.7)} />
          </g>
          <g transform="translate(336 62)">
            <use href={`#${id('face-s')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.7)} />
          </g>
          <g transform="translate(46 192)">
            <g className="gt-portrait gt-wink gt-wink-b" style={t(1.7)}>
              <circle r="20" fill="#2477A0" />
              <circle r="16" fill="#8DD3EC" />
              <circle cx="-11" cy="-12" r="4.5" fill="#8DD3EC" stroke="#1B4D6E" strokeWidth="1.5" />
              <circle cx="11" cy="-12" r="4.5" fill="#8DD3EC" stroke="#1B4D6E" strokeWidth="1.5" />
              <path d="M-14 4c0-12 5-17 14-17s14 5 14 17c0 8-6 12-14 12s-14-4-14-12z" fill="#8DD3EC" />
              <path d="M-7 15a7 6 0 0 1 14 0z" fill="#fff" />
              <g className="gt-face-eyes">
                <circle cx="-6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
                <circle cx="6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
                <circle cx="-5" cy="-3" r="2" fill="#1B4D6E" />
                <circle cx="7" cy="-3" r="2" fill="#1B4D6E" />
              </g>
              <ellipse cy="4" rx="3" ry="2" fill="#1B4D6E" />
              <rect x="-1.8" y="5.5" width="3.6" height="3.5" rx="0.8" fill="#fff" />
            </g>
          </g>
          <g transform="translate(240 38)">
            <use href={`#${id('face-b')}`} x="-22" y="-22" width="44" height="44" className="gt-portrait" style={t(1.7)} />
          </g>
          <g transform="translate(388 94)">
            <g className="gt-portrait gt-wink gt-wink-a" style={t(1.7)}>
              <circle r="20" fill="#2A9D8F" />
              <circle r="16" fill="#D8BFA0" />
              <circle cx="-11" cy="-12" r="4.5" fill="#D8BFA0" stroke="#1B4D6E" strokeWidth="1.5" />
              <circle cx="11" cy="-12" r="4.5" fill="#D8BFA0" stroke="#1B4D6E" strokeWidth="1.5" />
              <path d="M-14 4c0-12 5-17 14-17s14 5 14 17c0 8-6 12-14 12s-14-4-14-12z" fill="#D8BFA0" />
              <g className="gt-face-eyes">
                <circle cx="-6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
                <circle cx="6" cy="-3" r="5" fill="#fff" stroke="#1B4D6E" strokeWidth="1.5" />
                <circle cx="-5" cy="-3" r="2" fill="#1B4D6E" />
                <circle cx="7" cy="-3" r="2" fill="#1B4D6E" />
              </g>
              <ellipse cy="4" rx="3" ry="2" fill="#1B4D6E" />
              <rect x="-1.8" y="5.5" width="3.6" height="3.5" rx="0.8" fill="#fff" />
            </g>
          </g>
        </g>
      </g>
      <g clipPath={url('hide')} className="gt-gopher">
        <g className="gt-peek">
          <g transform="translate(148 342) rotate(9) scale(.86)">
            <g className="gt-gopher-feet">
              <ellipse cx="-30" cy="112" rx="18" ry="9" fill="#F4A261" stroke="#1B4D6E" strokeLinejoin="round" strokeWidth="4" />
              <ellipse cx="38" cy="116" rx="18" ry="9" fill="#F4A261" stroke="#1B4D6E" strokeLinejoin="round" strokeWidth="4" transform="rotate(-20 38 116)" />
            </g>
            <g className="gt-gopher-ears">
              <circle cx="-56" cy="-92" r="15" fill="#6CC6E4" stroke="#1B4D6E" strokeLinejoin="round" strokeWidth="5" />
              <circle cx="-56" cy="-92" r="6" fill="#2F7FA3" />
              <circle cx="50" cy="-118" r="15" fill="#6CC6E4" stroke="#1B4D6E" strokeLinejoin="round" strokeWidth="5" />
              <circle cx="50" cy="-118" r="6" fill="#2F7FA3" />
            </g>
            <path d="M-66 -62C-68 -110 -30 -128 4 -128C44 -128 72 -106 72 -62L74 58C74 98 44 114 6 114C-38 114 -66 96 -68 56Z" fill="#6CC6E4" stroke="#1B4D6E" strokeLinejoin="round" strokeWidth="5" className="gt-gopher-body" />
            <path d="M24 -18C52 -18 64 12 64 44C64 82 48 102 22 102C-4 102 -16 78 -16 42C-16 8 -2 -18 24 -18Z" fill="#fff" className="gt-gopher-belly" />
            <g fill="#F4A261" opacity="0.8" className="gt-gopher-cheeks">
              <ellipse cx="-40" cy="-30" rx="10" ry="6" />
              <ellipse cx="50" cy="-40" rx="10" ry="6" />
            </g>
            <g className="gt-gopher-eyes">
              <g className="gt-eye">
                <circle cx="-28" cy="-72" r="25" fill="#fff" stroke="#1B4D6E" strokeWidth="4.5" />
                <g fill="#1B4D6E" className="gt-pupil">
                  <circle cx="-19" cy="-78" r="9.5" />
                  <circle cx="-16" cy="-81" r="3" fill="#fff" />
                </g>
              </g>
              <g className="gt-eye">
                <circle cx="30" cy="-82" r="25" fill="#fff" stroke="#1B4D6E" strokeWidth="4.5" />
                <g fill="#1B4D6E" className="gt-pupil">
                  <circle cx="39" cy="-88" r="9.5" />
                  <circle cx="42" cy="-91" r="3" fill="#fff" />
                </g>
              </g>
            </g>
            <g className="gt-gopher-nose">
              <ellipse cx="4" cy="-44" rx="17" ry="12" fill="#F2B37A" stroke="#1B4D6E" strokeWidth="3.5" />
              <ellipse cx="4" cy="-51" rx="9" ry="6" fill="#1B4D6E" />
            </g>
            <path d="M-3 -34h12v9a3 3 0 0 1-3 3h-6a3 3 0 0 1-3-3z" fill="#fff" stroke="#1B4D6E" strokeWidth="3" className="gt-gopher-teeth" />
          </g>
        </g>
      </g>
      <g className="gt-trunk">
        <path d="M148 462C186 458 208 444 214 414C221 384 220 336 220 296C220 282 219 270 216 258L272 258C268 272 267 284 267 298C267 342 270 392 292 424C308 446 334 456 364 462C334 468 308 465 292 458C285 466 275 472 262 477C254 469 249 462 243 456C216 466 182 468 148 462Z" fill={url('wood')} />
        <g fill="none" stroke="#9FD3E0" strokeOpacity="0.4" strokeWidth="3" strokeLinecap="round">
          <path d="M236 452C242 410 232 360 234 300C235 285 234 274 236 266" />
          <path d="M254 446C258 404 250 350 254 300C256 285 254 274 256 266" />
          <path d="M226 426C218 412 206 444 176 456" />
          <path d="M278 420C288 440 306 450 332 458" />
        </g>
      </g>
      <g transform="translate(148 342) rotate(9) scale(.86)" className="gt-gopher-paws">
        <g className="gt-paw gt-paw-far">
          <g transform="translate(83 -60) rotate(-24) scale(0.8)">
            <path d="M-11 -10C-2 -15 12 -14 17 -6C21 1 18 10 9 12C1 14 -8 12 -12 6C-15 1 -15 -6 -11 -10Z" fill="#F4A97A" stroke="#1B4D6E" strokeLinejoin="round" strokeLinecap="round" strokeWidth="5.6" />
            <path d="M17.5 -1.5C14.5 -0.8 12 -0.8 9.5 -1.6M15.5 5.2C12.5 5.4 10 4.8 8 3.8" fill="none" stroke="#1B4D6E" strokeLinejoin="round" strokeLinecap="round" strokeWidth="2.8" />
          </g>
        </g>
        <g className="gt-paw gt-arm">
          <path d="M47.9 8.4C49.6 9.6 54.8 13.4 58.3 15.5C61.8 17.6 65.3 19.5 69 21C72.6 22.4 76.4 23.5 80.2 24.1C84 24.6 88 24.7 91.7 24.2C95.4 23.7 99.1 22.5 102.4 21C105.7 19.6 108.8 17.5 111.6 15.3C114.5 13.1 117 10.5 119.3 7.9C121.7 5.3 124.8 1.1 125.9 -0.3A12.5 12.5 0 0 0 106.1 -15.7C105.4 -15 103.1 -12.8 101.5 -11.8C99.9 -10.8 98.1 -10.2 96.6 -9.8C95.1 -9.4 93.6 -9.3 92.2 -9.2C90.8 -9.1 89.6 -9.1 88.3 -9.2C87 -9.2 85.9 -9.2 84.4 -9.3C83 -9.4 81.5 -9.5 79.8 -10C78.1 -10.4 76.1 -11 74.2 -12.1C72.3 -13.1 69.1 -15.7 68.1 -16.4A16 16 0 0 0 47.9 8.4Z" fill="#6CC6E4" stroke="#1B4D6E" strokeLinejoin="round" strokeLinecap="round" strokeWidth="5" />
          <g transform="translate(121 -11) rotate(-12) scale(1.1)">
            <path d="M-11 -10C-2 -15 12 -14 17 -6C21 1 18 10 9 12C1 14 -8 12 -12 6C-15 1 -15 -6 -11 -10Z" fill="#F4A97A" stroke="#1B4D6E" strokeLinejoin="round" strokeLinecap="round" strokeWidth="4.3" />
            <path d="M17.5 -1.5C14.5 -0.8 12 -0.8 9.5 -1.6M15.5 5.2C12.5 5.4 10 4.8 8 3.8" fill="none" stroke="#1B4D6E" strokeLinejoin="round" strokeLinecap="round" strokeWidth="2.1" />
          </g>
        </g>
      </g>
      {full && (
        <g className="gt-wordmark">
          <path fill={colours.go} d="M88.5 573.2Q79.8 573.2 72.6 570.5Q65.4 567.7 60 562.6Q54.7 557.5 51.7 550.7Q48.7 543.8 48.7 535.6Q48.7 527.4 51.7 520.5Q54.7 513.7 60.1 508.6Q65.5 503.5 72.8 500.7Q80 498 88.8 498Q98.4 498 106.2 501.2Q113.9 504.4 119.2 510.5L108.4 520.5Q104.5 516.4 99.8 514.3Q95.1 512.3 89.6 512.3Q84.3 512.3 79.9 514Q75.6 515.6 72.4 518.8Q69.2 521.9 67.5 526.1Q65.8 530.4 65.8 535.6Q65.8 540.7 67.5 545Q69.2 549.2 72.4 552.4Q75.6 555.6 79.9 557.2Q84.2 558.9 89.4 558.9Q94.4 558.9 99.2 557.2Q100.8 556.7 102.5 555.9V534.5H117.9V564Q112 568.5 104.1 570.9Q96.3 573.2 88.5 573.2ZM159 572.8Q150 572.8 143.1 569.1Q136.2 565.3 132.2 558.8Q128.2 552.3 128.2 544Q128.2 535.6 132.2 529.1Q136.2 522.6 143.1 518.9Q150 515.2 159 515.2Q167.8 515.2 174.8 518.9Q181.7 522.6 185.7 529Q189.7 535.5 189.7 544Q189.7 552.3 185.7 558.8Q181.7 565.3 174.8 569.1Q167.8 572.8 159 572.8ZM159 559.5Q163 559.5 166.3 557.6Q169.5 555.8 171.3 552.3Q173.2 548.8 173.2 544Q173.2 539.1 171.3 535.7Q169.5 532.3 166.3 530.4Q163 528.5 159 528.5Q154.9 528.5 151.7 530.4Q148.5 532.3 146.5 535.7Q144.6 539.1 144.6 544Q144.6 548.8 146.5 552.3Q148.5 555.8 151.7 557.6Q154.9 559.5 159 559.5Z" className="gt-wordmark-go" />
          <path fill={colours.tree} d="M218.7 572V512.9H195.4V499.2H258.8V512.9H235.5V572ZM266.7 572V516H282.2V523.4Q284.5 520.2 288.1 518.2Q293.6 515.2 301.5 515.2V530.2Q300.4 530.1 299.6 530Q298.8 530 297.8 530Q291.2 530 287.1 533.8Q283 537.6 283 545.6V572ZM339.3 572.8Q329.8 572.8 322.5 569.1Q315.3 565.3 311.4 558.8Q307.4 552.3 307.4 544Q307.4 535.6 311.3 529.1Q315.2 522.6 322 518.9Q328.7 515.2 337.3 515.2Q345.5 515.2 352.1 518.7Q358.7 522.2 362.5 528.7Q366.4 535.2 366.4 544.2Q366.4 545.2 366.3 546.4Q366.2 547.6 366.1 548.6H323.7Q324.3 550.8 325.4 552.7Q327.4 556.2 331.1 558Q334.8 559.8 339.7 559.8Q344.2 559.8 347.6 558.5Q351 557.1 353.8 554.4L362.4 563.8Q358.6 568.2 352.7 570.5Q346.9 572.8 339.3 572.8ZM323.5 539.1H351.1Q350.7 536.5 349.5 534.4Q347.8 531.1 344.6 529.3Q341.5 527.5 337.4 527.5Q333.2 527.5 330 529.3Q326.9 531.1 325.1 534.4Q323.9 536.5 323.5 539.1ZM405 572.8Q395.4 572.8 388.2 569.1Q380.9 565.3 377 558.8Q373 552.3 373 544Q373 535.6 376.9 529.1Q380.8 522.6 387.6 518.9Q394.3 515.2 402.9 515.2Q411.1 515.2 417.7 518.7Q424.3 522.2 428.1 528.7Q432 535.2 432 544.2Q432 545.2 431.9 546.4Q431.8 547.6 431.7 548.6H389.4Q389.9 550.8 391 552.7Q393 556.2 396.7 558Q400.4 559.8 405.4 559.8Q409.8 559.8 413.2 558.5Q416.6 557.1 419.4 554.4L428 563.8Q424.2 568.2 418.4 570.5Q412.5 572.8 405 572.8ZM389.1 539.1H416.7Q416.3 536.5 415.1 534.4Q413.4 531.1 410.3 529.3Q407.1 527.5 403 527.5Q398.8 527.5 395.6 529.3Q392.5 531.1 390.7 534.4Q389.6 536.5 389.1 539.1Z" className="gt-wordmark-tree" />
          <path fill={colours.tagline} d="M24 612.2Q22.5 612.2 21.2 611.7Q20 611.2 19 610.3Q18.1 609.4 17.6 608.2Q17.1 607 17.1 605.5Q17.1 604.1 17.6 602.9Q18.1 601.6 19 600.7Q20 599.8 21.3 599.4Q22.6 598.9 24.1 598.9Q25.7 598.9 27 599.4Q28.4 599.9 29.3 601L27.7 602.5Q27 601.7 26.1 601.3Q25.2 601 24.2 601Q23.2 601 22.3 601.3Q21.4 601.6 20.8 602.3Q20.2 602.9 19.8 603.7Q19.5 604.5 19.5 605.5Q19.5 606.5 19.8 607.3Q20.2 608.2 20.8 608.8Q21.4 609.4 22.3 609.7Q23.1 610.1 24.2 610.1Q25.1 610.1 26 609.8Q26.4 609.6 26.8 609.4V605.4H29.1V610.5Q28.1 611.4 26.7 611.8Q25.4 612.2 24 612.2ZM40.6 612.2Q39.1 612.2 37.8 611.7Q36.6 611.2 35.6 610.3Q34.7 609.4 34.2 608.2Q33.6 607 33.6 605.5Q33.6 604.1 34.2 602.9Q34.7 601.7 35.6 600.8Q36.6 599.9 37.8 599.4Q39.1 598.9 40.6 598.9Q42.1 598.9 43.4 599.4Q44.7 599.9 45.6 600.8Q46.6 601.7 47.1 602.9Q47.6 604.1 47.6 605.5Q47.6 607 47.1 608.2Q46.6 609.4 45.6 610.3Q44.7 611.2 43.4 611.7Q42.1 612.2 40.6 612.2ZM40.6 610.1Q41.6 610.1 42.4 609.7Q43.3 609.4 43.9 608.8Q44.5 608.2 44.8 607.3Q45.2 606.5 45.2 605.5Q45.2 604.5 44.8 603.7Q44.5 602.9 43.9 602.3Q43.3 601.6 42.4 601.3Q41.6 601 40.6 601Q39.6 601 38.8 601.3Q38 601.6 37.4 602.3Q36.7 602.9 36.4 603.7Q36.1 604.5 36.1 605.5Q36.1 606.5 36.4 607.3Q36.7 608.2 37.4 608.8Q38 609.4 38.8 609.7Q39.6 610.1 40.6 610.1ZM51.7 607.8V605.9H56.8V607.8ZM61.9 612V599H67.2Q68.9 599 70.1 599.6Q71.4 600.2 72 601.2Q72.7 602.2 72.7 603.7Q72.7 605.1 72 606.1Q71.4 607.2 70.1 607.7Q68.9 608.3 67.2 608.3H64.3V612ZM64.3 606.2H67.1Q68.7 606.2 69.5 605.6Q70.3 604.9 70.3 603.7Q70.3 602.4 69.5 601.8Q68.7 601.1 67.1 601.1H64.3ZM83.7 612.2Q82.1 612.2 80.9 611.7Q79.6 611.2 78.6 610.3Q77.7 609.4 77.2 608.2Q76.7 607 76.7 605.5Q76.7 604.1 77.2 602.9Q77.7 601.7 78.6 600.8Q79.6 599.9 80.9 599.4Q82.1 598.9 83.6 598.9Q85.2 598.9 86.4 599.4Q87.7 599.9 88.6 600.8Q89.6 601.7 90.1 602.9Q90.6 604.1 90.6 605.5Q90.6 607 90.1 608.2Q89.6 609.4 88.6 610.3Q87.7 611.2 86.4 611.7Q85.2 612.2 83.7 612.2ZM83.6 610.1Q84.6 610.1 85.5 609.7Q86.3 609.4 86.9 608.8Q87.5 608.2 87.9 607.3Q88.2 606.5 88.2 605.5Q88.2 604.5 87.9 603.7Q87.5 602.9 86.9 602.3Q86.3 601.6 85.5 601.3Q84.6 601 83.6 601Q82.7 601 81.8 601.3Q81 601.6 80.4 602.3Q79.8 602.9 79.4 603.7Q79.1 604.5 79.1 605.5Q79.1 606.5 79.4 607.3Q79.8 608.2 80.4 608.8Q81 609.4 81.8 609.7Q82.7 610.1 83.6 610.1ZM98.5 612 94.2 599H96.7L99.9 608.9L103.3 599H105.5L108.8 608.9L112.1 599H114.4L110.1 612H107.6L104.4 602.4L101.1 612ZM118.9 612V599H128.4V601.1H121.3V604.4H127.6V606.4H121.3V610H128.6V612ZM133.6 612V599H138.9Q141.5 599 143 600.3Q144.5 601.5 144.5 603.7Q144.5 605.1 143.8 606.1Q143.1 607.1 141.9 607.7Q141.8 607.7 141.7 607.8L144.7 612H142.1L139.5 608.2Q139.2 608.2 139 608.2H136V612ZM136 606.2H138.8Q140.4 606.2 141.2 605.6Q142 604.9 142 603.7Q142 602.4 141.2 601.8Q140.4 601.1 138.8 601.1H136ZM149.5 612V599H158.9V601.1H151.9V604.4H158.1V606.4H151.9V610H159.2V612ZM164.1 612V599H169.8Q171.9 599 173.5 599.9Q175.1 600.7 176 602.1Q176.9 603.6 176.9 605.5Q176.9 607.5 176 608.9Q175.1 610.4 173.5 611.2Q171.9 612 169.8 612ZM166.6 610H169.7Q171.1 610 172.2 609.4Q173.3 608.9 173.9 607.9Q174.5 606.9 174.5 605.5Q174.5 604.2 173.9 603.2Q173.3 602.2 172.2 601.6Q171.1 601.1 169.7 601.1H166.6ZM195.2 612.2Q193.7 612.2 192.4 611.7Q191.1 611.2 190.2 610.3Q189.2 609.4 188.7 608.2Q188.2 607 188.2 605.5Q188.2 604.1 188.7 602.9Q189.2 601.6 190.2 600.7Q191.2 599.8 192.4 599.4Q193.7 598.9 195.2 598.9Q196.9 598.9 198.2 599.4Q199.5 599.9 200.4 601L198.9 602.5Q198.1 601.7 197.3 601.3Q196.4 601 195.3 601Q194.3 601 193.4 601.3Q192.6 601.6 191.9 602.3Q191.3 602.9 191 603.7Q190.6 604.5 190.6 605.5Q190.6 606.5 191 607.3Q191.3 608.2 191.9 608.8Q192.6 609.4 193.4 609.7Q194.3 610.1 195.3 610.1Q196.3 610.1 197.2 609.8Q197.6 609.6 198 609.4V605.4H200.3V610.5Q199.2 611.4 197.9 611.8Q196.6 612.2 195.2 612.2ZM205.7 612V599H215.2V601.1H208.1V604.4H214.4V606.4H208.1V610H215.4V612ZM220.4 612V599H222.4L229.5 607.8V599H231.9V612H229.9L222.8 603.2V612ZM237.7 612V599H247.2V601.1H240.1V604.4H246.4V606.4H240.1V610H247.4V612ZM250.6 612 256.4 599H258.8L264.6 612H262.1L260.8 609H254.3L253 612ZM260 607.1 257.6 601.5 255.1 607.1ZM268.5 612V599H271V610H277.7V612ZM288 612.2Q286.5 612.2 285.2 611.7Q283.9 611.2 283 610.3Q282 609.4 281.5 608.2Q281 607 281 605.5Q281 604.1 281.5 602.9Q282 601.7 283 600.8Q283.9 599.9 285.2 599.4Q286.5 598.9 288 598.9Q289.5 598.9 290.8 599.4Q292 599.9 293 600.8Q293.9 601.7 294.4 602.9Q295 604.1 295 605.5Q295 607 294.4 608.2Q293.9 609.4 293 610.3Q292 611.2 290.8 611.7Q289.5 612.2 288 612.2ZM288 610.1Q289 610.1 289.8 609.7Q290.6 609.4 291.2 608.8Q291.8 608.2 292.2 607.3Q292.5 606.5 292.5 605.5Q292.5 604.5 292.2 603.7Q291.8 602.9 291.2 602.3Q290.6 601.6 289.8 601.3Q289 601 288 601Q287 601 286.2 601.3Q285.4 601.6 284.7 602.3Q284.1 602.9 283.8 603.7Q283.4 604.5 283.4 605.5Q283.4 606.5 283.8 607.3Q284.1 608.2 284.7 608.8Q285.3 609.4 286.2 609.7Q287 610.1 288 610.1ZM305.9 612.2Q304.3 612.2 303.1 611.7Q301.8 611.2 300.9 610.3Q299.9 609.4 299.4 608.2Q298.9 607 298.9 605.5Q298.9 604.1 299.4 602.9Q299.9 601.6 300.9 600.7Q301.8 599.8 303.1 599.4Q304.4 598.9 305.9 598.9Q307.5 598.9 308.9 599.4Q310.2 599.9 311.1 601L309.6 602.5Q308.8 601.7 307.9 601.3Q307.1 601 306 601Q305 601 304.1 601.3Q303.2 601.6 302.6 602.3Q302 602.9 301.6 603.7Q301.3 604.5 301.3 605.5Q301.3 606.5 301.6 607.3Q302 608.2 302.6 608.8Q303.2 609.4 304.1 609.7Q304.9 610.1 306 610.1Q306.9 610.1 307.9 609.8Q308.3 609.6 308.6 609.4V605.4H310.9V610.5Q309.9 611.4 308.6 611.8Q307.2 612.2 305.9 612.2ZM319.6 612V607.5L314.5 599H317.1L320.8 605.4L324.7 599H327L322 607.4V612ZM342.3 612.2Q340.8 612.2 339.4 611.8Q338 611.3 337.2 610.6L338.1 608.8Q338.8 609.4 340 609.8Q341.1 610.2 342.3 610.2Q343.4 610.2 344 610Q344.6 609.7 344.9 609.4Q345.2 609 345.2 608.5Q345.2 607.9 344.8 607.6Q344.4 607.2 343.7 607Q343 606.8 342.2 606.6Q341.4 606.4 340.5 606.1Q339.7 605.9 339 605.5Q338.4 605.1 337.9 604.4Q337.5 603.8 337.5 602.7Q337.5 601.7 338.1 600.8Q338.6 599.9 339.8 599.4Q341 598.9 342.7 598.9Q343.9 598.9 345 599.2Q346.2 599.5 347 600L346.3 601.9Q345.4 601.4 344.5 601.1Q343.6 600.9 342.7 600.9Q341.7 600.9 341.1 601.1Q340.5 601.3 340.2 601.7Q339.9 602.1 339.9 602.6Q339.9 603.2 340.3 603.6Q340.7 603.9 341.4 604.1Q342.1 604.3 342.9 604.5Q343.7 604.7 344.6 605Q345.4 605.2 346.1 605.6Q346.7 606 347.2 606.7Q347.6 607.3 347.6 608.3Q347.6 609.4 347 610.3Q346.4 611.1 345.3 611.7Q344.1 612.2 342.3 612.2ZM358.3 612.2Q356.8 612.2 355.5 611.7Q354.3 611.2 353.3 610.3Q352.4 609.4 351.9 608.2Q351.3 607 351.3 605.5Q351.3 604.1 351.9 602.9Q352.4 601.7 353.3 600.8Q354.3 599.9 355.5 599.4Q356.8 598.9 358.3 598.9Q359.8 598.9 361.1 599.4Q362.4 599.9 363.3 600.8Q364.2 601.7 364.8 602.9Q365.3 604.1 365.3 605.5Q365.3 607 364.8 608.2Q364.2 609.4 363.3 610.3Q362.4 611.2 361.1 611.7Q359.8 612.2 358.3 612.2ZM358.3 610.1Q359.3 610.1 360.1 609.7Q361 609.4 361.6 608.8Q362.2 608.2 362.5 607.3Q362.9 606.5 362.9 605.5Q362.9 604.5 362.5 603.7Q362.2 602.9 361.6 602.3Q361 601.6 360.1 601.3Q359.3 601 358.3 601Q357.3 601 356.5 601.3Q355.7 601.6 355.1 602.3Q354.4 602.9 354.1 603.7Q353.8 604.5 353.8 605.5Q353.8 606.5 354.1 607.3Q354.4 608.2 355.1 608.8Q355.7 609.4 356.5 609.7Q357.3 610.1 358.3 610.1ZM370.1 612V599H379.6V601.1H372.5V605H378.8V607H372.5V612ZM386.8 612V601.1H382.6V599H393.5V601.1H389.3V612ZM400.7 612 396.4 599H398.9L402.1 608.9L405.5 599H407.7L411 608.9L414.3 599H416.6L412.3 612H409.7L406.5 602.4L403.3 612ZM419.3 612 425.1 599H427.5L433.3 612H430.8L429.5 609H423L421.8 612ZM428.7 607.1 426.3 601.5 423.9 607.1ZM437.3 612V599H442.6Q445.2 599 446.6 600.3Q448.1 601.5 448.1 603.7Q448.1 605.1 447.5 606.1Q446.8 607.1 445.6 607.7Q445.5 607.7 445.4 607.8L448.3 612H445.8L443.1 608.2Q442.9 608.2 442.6 608.2H439.7V612ZM439.7 606.2H442.5Q444.1 606.2 444.9 605.6Q445.7 604.9 445.7 603.7Q445.7 602.4 444.9 601.8Q444.1 601.1 442.5 601.1H439.7ZM453.1 612V599H462.6V601.1H455.5V604.4H461.8V606.4H455.5V610H462.8V612Z" className="gt-tagline" />
        </g>
      )}
    </svg>
  )
}
