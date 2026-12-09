import { safeNext } from '../safeNext'

test.each([
  ['/listings/new', '/listings/new'],
  ['/x?a=1', '/x?a=1'],
  ['/x?a=1&b=2#topo', '/x?a=1&b=2#topo'],
  ['/x#topo', '/x#topo'],
  [null, '/'],
  ['', '/'],
  ['https://evil.com', '/'],
  ['javascript:alert(1)', '/'],
  ['//evil.com', '/'],
  ['/\\evil.com', '/'],
  ['/\t/evil.com', '/'],
  ['/\n/evil.com', '/'],
  ['/\r/evil.com', '/'],
  [' /x', '/'],
  ['/ x', '/'],
  ['listings', '/'],
])('safeNext(%j) = %s', (input, out) => {
  expect(safeNext(input)).toBe(out)
})

// Os "/" codificados ficam como texto no caminho: o navegador não os lê como "//", então é interno.
test('/%2F%2Fevil.com continua caminho interno, sem virar outro host', () => {
  expect(safeNext('/%2F%2Fevil.com')).toBe('/%2F%2Fevil.com')
})
