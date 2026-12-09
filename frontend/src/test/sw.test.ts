import swSource from '../../public/sw.js?raw'

type Listener = (e: unknown) => void

// Roda o sw.js num `self` falso, com Cache Storage e fetch simulados.
function loadServiceWorker(fetchReply: () => Promise<Response>) {
  const listeners: Record<string, Listener> = {}
  const cache = { put: vi.fn(async () => {}), addAll: vi.fn(async () => {}) }
  const caches = {
    open: vi.fn(async () => cache),
    match: vi.fn(async () => undefined),
    keys: vi.fn(async () => ['cecap-antigo']),
    delete: vi.fn(async () => true),
  }
  const self = {
    addEventListener: (type: string, fn: Listener) => { listeners[type] = fn },
    location: { origin: 'https://app.test' },
    skipWaiting: vi.fn(),
    clients: { claim: vi.fn() },
  }
  new Function('self', 'caches', 'fetch', swSource)(self, caches, vi.fn(fetchReply))

  const navigate = (path: string) => {
    let responded: Promise<Response> | undefined
    listeners.fetch({
      request: { method: 'GET', url: `https://app.test${path}`, mode: 'navigate' },
      respondWith: (p: Promise<Response>) => { responded = p },
    })
    return responded
  }

  const fetchAsset = async (path: string) => {
    let responded: Promise<Response> | undefined
    listeners.fetch({
      request: { method: 'GET', url: `https://app.test${path}`, mode: 'cors' },
      respondWith: (p: Promise<Response>) => { responded = p },
    })
    const res = await responded!
    await new Promise(r => setTimeout(r, 0)) // deixa o caches.open(...).then(put) rodar
    return res
  }
  return { listeners, cache, caches, fetchAsset, navigate }
}

test('guarda no cache respostas OK', async () => {
  const sw = loadServiceWorker(async () => new Response('js', { status: 200 }))
  const res = await sw.fetchAsset('/assets/app.js')
  expect(res.status).toBe(200)
  expect(sw.cache.put).toHaveBeenCalledTimes(1)
})

test.each([404, 500])('não guarda no cache resposta %i', async status => {
  const sw = loadServiceWorker(async () => new Response('erro', { status }))
  const res = await sw.fetchAsset('/assets/app.js')
  expect(res.status).toBe(status)
  expect(sw.cache.put).not.toHaveBeenCalled()
})

test('o nome do cache traz a marca da build, trocada pelo plugin do Vite', () => {
  expect(swSource).toMatch(/const CACHE = 'cecap-__BUILD_ID__'/)
})

test('activate apaga caches de outras builds', async () => {
  const sw = loadServiceWorker(async () => new Response())
  let done: Promise<unknown> | undefined
  sw.listeners.activate({ waitUntil: (p: Promise<unknown>) => { done = p } })
  await done
  expect(sw.caches.delete).toHaveBeenCalledWith('cecap-antigo')
})

test.each(['/llms.txt', '/robots.txt', '/sitemap.xml', '/s/abc-123'])(
  'navegação a %s (servida pela API) não é respondida pelo SW',
  path => {
    const sw = loadServiceWorker(async () => { throw new Error('offline') })
    expect(sw.navigate(path)).toBeUndefined()
  },
)

test('navegação comum offline cai no index.html', async () => {
  const sw = loadServiceWorker(async () => { throw new Error('offline') })
  const shell = new Response('shell')
  sw.caches.match.mockResolvedValueOnce(shell as never)
  const res = await sw.navigate('/anuncios/1')
  expect(res).toBe(shell)
  expect(sw.caches.match).toHaveBeenCalledWith('/index.html')
})
