// A marca no nome do cache é trocada a cada build pelo plugin stampServiceWorker (vite.config.ts):
// sw.js muda, o navegador instala a versão nova e o activate apaga o cache antigo.
const CACHE = 'cecap-__BUILD_ID__'
const SHELL = ['/', '/index.html', '/manifest.json']

self.addEventListener('install', e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(SHELL)))
  self.skipWaiting()
})

self.addEventListener('activate', e => {
  e.waitUntil(caches.keys().then(keys => Promise.all(keys.filter(k => k !== CACHE).map(k => caches.delete(k)))))
  self.clients.claim()
})

self.addEventListener('fetch', e => {
  const { request } = e
  const url = new URL(request.url)
  // Só GETs do próprio app. API (/api ou outro domínio) e uploads passam direto pela rede.
  if (request.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api')) return

  // /llms.txt, /robots.txt, /sitemap.xml e /s/:id são servidas pela API no mesmo domínio, sem prefixo:
  // não são telas do app, então não podem cair no index.html offline.
  if (['/llms.txt', '/robots.txt', '/sitemap.xml'].includes(url.pathname) || url.pathname.startsWith('/s/')) return

  if (request.mode === 'navigate') {
    e.respondWith(fetch(request).catch(() => caches.match('/index.html')))
    return
  }
  e.respondWith(
    fetch(request)
      .then(res => {
        // 404/500 no cache viraria a resposta "offline" daquele arquivo
        if (res.ok) {
          const copy = res.clone()
          caches.open(CACHE).then(c => c.put(request, copy))
        }
        return res
      })
      .catch(() => caches.match(request)),
  )
})
