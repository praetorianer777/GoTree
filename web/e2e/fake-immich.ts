import { randomBytes } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http'
import { fileURLToPath } from 'node:url'
import { crc32, deflateSync } from 'node:zlib'

/**
 * A tiny Immich for the end-to-end tests: the people and photos of
 * fixtures/immich.json behind an API key, with the endpoints GoTree uses.
 * The photos are drawn here, a coloured ground with a lighter square per
 * face, so no binary fixtures are needed. POST /__fake/outage?on=1 makes it
 * answer 503 to everything, as if Immich were down, until ?on=0.
 */

type RGB = [number, number, number]
interface FakePerson {
  id: string
  name: string | null
  birthDate: string | null
  color: RGB
}
interface FakeAsset {
  id: string
  fileName: string
  heic?: boolean
  taken: string
  width: number
  height: number
  background: RGB
  faces: { person: string; box: [number, number, number, number] }[]
}
interface Fixture {
  keys: Record<string, string[] | null>
  people: FakePerson[]
  assets: FakeAsset[]
}

const fixture = JSON.parse(
  readFileSync(fileURLToPath(new URL('./fixtures/immich.json', import.meta.url)), 'utf8'),
) as Fixture

export const fakeImmichKey = 'e2e-immich-key-full-0001'
export const fakeImmichLimitedKey = 'e2e-immich-key-limited-0002'
export const fakeImmichPeople = fixture.people
export const fakeImmichAssets = fixture.assets

function chunk(type: string, data: Buffer) {
  const len = Buffer.alloc(4)
  len.writeUInt32BE(data.length)
  const body = Buffer.concat([Buffer.from(type, 'ascii'), data])
  const crc = Buffer.alloc(4)
  crc.writeUInt32BE(crc32(body))
  return Buffer.concat([len, body, crc])
}

/** An RGB PNG of the given size; paint picks each pixel's colour. */
function png(width: number, height: number, paint: (x: number, y: number) => RGB) {
  const raw = Buffer.alloc((width * 3 + 1) * height)
  for (let y = 0; y < height; y++) {
    const row = y * (width * 3 + 1)
    for (let x = 0; x < width; x++) {
      const [r, g, b] = paint(x, y)
      raw[row + 1 + x * 3] = r
      raw[row + 2 + x * 3] = g
      raw[row + 3 + x * 3] = b
    }
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0)
  header.writeUInt32BE(height, 4)
  header[8] = 8
  header[9] = 2
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

const lighten = ([r, g, b]: RGB, by = 0.45): RGB =>
  [r + (255 - r) * by, g + (255 - g) * by, b + (255 - b) * by].map(Math.round) as RGB

function assetImage(a: FakeAsset, scale = 1) {
  const w = Math.round(a.width * scale)
  const h = Math.round(a.height * scale)
  return png(w, h, (x, y) => {
    const px = x / scale
    const py = y / scale
    for (const f of a.faces) {
      const [x1, y1, x2, y2] = f.box
      if (px >= x1 && px < x2 && py >= y1 && py < y2) {
        const person = fixture.people.find((p) => p.id === f.person)
        return lighten(person?.color ?? [200, 200, 200])
      }
    }
    const shade = 0.85 + 0.15 * (py / a.height)
    return a.background.map((c) => Math.round(c * shade)) as RGB
  })
}

function personImage(p: FakePerson) {
  return png(96, 96, (x, y) => ((x - 48) ** 2 + (y - 44) ** 2 < 30 ** 2 ? lighten(p.color) : p.color))
}

function personJSON(p: FakePerson) {
  return {
    id: p.id,
    name: p.name ?? '',
    birthDate: p.birthDate,
    isHidden: false,
    thumbnailPath: '/x',
    color: '#888888',
  }
}

function assetJSON(a: FakeAsset) {
  const people = [...new Set(a.faces.map((f) => f.person))].map((id) =>
    personJSON(fixture.people.find((p) => p.id === id)!),
  )
  return {
    id: a.id,
    type: 'IMAGE',
    originalFileName: a.fileName,
    originalMimeType: a.heic ? 'image/heic' : 'image/png',
    localDateTime: a.taken,
    fileCreatedAt: a.taken,
    width: a.width,
    height: a.height,
    isTrashed: false,
    exifInfo: { fileSizeInByte: a.width * a.height * 3 },
    people,
  }
}

function send(res: ServerResponse, status: number, body: unknown) {
  res.writeHead(status, { 'Content-Type': 'application/json' })
  res.end(JSON.stringify(body))
}

function sendImage(res: ServerResponse, data: Buffer, type = 'image/png') {
  res.writeHead(200, { 'Content-Type': type, 'Content-Length': data.length })
  res.end(data)
}

async function readBody(req: IncomingMessage) {
  const parts: Buffer[] = []
  for await (const c of req) parts.push(c as Buffer)
  try {
    return JSON.parse(Buffer.concat(parts).toString('utf8') || '{}') as Record<string, unknown>
  } catch {
    return {}
  }
}

let outage = false

function handle(req: IncomingMessage, res: ServerResponse) {
  const url = new URL(req.url ?? '/', 'http://fake')
  const path = url.pathname
  if (path === '/__fake/outage' && req.method === 'POST') {
    outage = url.searchParams.get('on') === '1'
    res.writeHead(204)
    return res.end()
  }
  if (outage) return send(res, 503, { message: 'Service Unavailable', statusCode: 503 })
  if (path === '/api/server/ping') return send(res, 200, { res: 'pong' })
  const key = String(req.headers['x-api-key'] ?? '')
  if (!(key in fixture.keys)) return send(res, 401, { message: 'Invalid API key', statusCode: 401 })
  const perms = fixture.keys[key]
  const allowed = (perm: string) => {
    if (!perms || perms.includes(perm)) return true
    send(res, 403, { message: `Missing required permission: ${perm}`, error: 'Forbidden', statusCode: 403 })
    return false
  }
  const notFound = (perm: string) => send(res, 400, { message: `Not found or no ${perm} access`, statusCode: 400 })

  if (path === '/api/server/about') {
    if (allowed('server.about')) send(res, 200, { version: 'v2.5.0', versionUrl: '', licensed: false })
    return
  }
  if (path === '/api/people') {
    if (!allowed('person.read')) return
    const page = Math.max(Number(url.searchParams.get('page')) || 1, 1)
    const size = Math.max(Number(url.searchParams.get('size')) || 500, 1)
    const all = fixture.people
    const items = all.slice((page - 1) * size, page * size)
    return send(res, 200, {
      people: items.map(personJSON),
      total: all.length,
      hidden: 0,
      hasNextPage: page * size < all.length,
    })
  }
  const person = path.match(/^\/api\/people\/([^/]+)(\/thumbnail)?$/)
  if (person) {
    if (!allowed('person.read')) return
    const p = fixture.people.find((x) => x.id === person[1])
    if (!p) return send(res, 404, { message: 'Person not found' })
    return person[2] ? sendImage(res, personImage(p)) : send(res, 200, personJSON(p))
  }
  if (path === '/api/search/metadata' && req.method === 'POST') {
    if (!allowed('asset.read')) return
    void readBody(req).then((body) => {
      const ids = (body.personIds as string[] | undefined) ?? []
      const page = Math.max(Number(body.page) || 1, 1)
      const size = Math.max(Number(body.size) || 100, 1)
      const found = fixture.assets.filter((a) => ids.length === 0 || a.faces.some((f) => ids.includes(f.person)))
      const items = found.slice((page - 1) * size, page * size)
      const next = page * size < found.length ? String(page + 1) : null
      send(res, 200, {
        assets: {
          items: items.map(assetJSON),
          total: items.length,
          count: items.length,
          nextPage: next,
          nextCursor: null,
        },
      })
    })
    return
  }
  if (path === '/api/faces') {
    if (!allowed('face.read')) return
    const a = fixture.assets.find((x) => x.id === url.searchParams.get('id'))
    if (!a) return notFound('asset.read')
    return send(
      res,
      200,
      a.faces.map((f, i) => ({
        id: `${a.id.slice(0, 30)}${String(i).padStart(6, '0')}`,
        boundingBoxX1: f.box[0],
        boundingBoxY1: f.box[1],
        boundingBoxX2: f.box[2],
        boundingBoxY2: f.box[3],
        imageWidth: a.width,
        imageHeight: a.height,
        sourceType: 'machine-learning',
        person: personJSON(fixture.people.find((p) => p.id === f.person)!),
      })),
    )
  }
  const asset = path.match(/^\/api\/assets\/([^/]+)(?:\/(thumbnail|original))?$/)
  if (asset) {
    const perm = asset[2] === 'thumbnail' ? 'asset.view' : asset[2] === 'original' ? 'asset.download' : 'asset.read'
    if (!allowed(perm)) return
    const a = fixture.assets.find((x) => x.id === asset[1])
    if (!a) return notFound(perm)
    if (!asset[2]) return send(res, 200, assetJSON(a))
    if (asset[2] === 'thumbnail')
      return sendImage(res, assetImage(a, url.searchParams.get('size') === 'thumbnail' ? 0.5 : 1))
    // Originals differ on every download, like after an edit in Immich,
    // so the desktop and phone runs each import a photo of their own.
    if (a.heic)
      return sendImage(
        res,
        Buffer.concat([Buffer.from('\0\0\0\x18ftypheic\0\0\0\0mif1heic'), randomBytes(64)]),
        'image/heic',
      )
    return sendImage(res, Buffer.concat([assetImage(a), randomBytes(16)]))
  }
  send(res, 404, { message: `Cannot ${req.method} ${path}`, statusCode: 404 })
}

/** Starts the fake on the first free port from `from` on. */
export async function startFakeImmich(from: number): Promise<{ server: Server; url: string }> {
  for (let port = from; port < from + 50; port++) {
    const server = createServer(handle)
    const ok = await new Promise<boolean>((resolve) => {
      server.once('error', () => resolve(false))
      server.listen(port, '127.0.0.1', () => resolve(true))
    })
    if (ok) return { server, url: `http://127.0.0.1:${port}` }
  }
  throw new Error(`no free port for the fake Immich from ${from}`)
}
