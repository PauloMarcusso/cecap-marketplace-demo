import { useEffect, useState } from 'react'
import { adminApi } from '../../api/admin'
import type { AdminNeighborhood, NeighborhoodMerge, NeighborhoodRef } from '../../api/types'
import { apiErrorMessage } from '../../lib/apiError'
import { neighborhoodLabel } from '../../lib/format'
import { LONG_QUERY_MESSAGE, MAX_QUERY, MIN_QUERY, SEARCH_DELAY_MS } from '../../lib/search'
import { errorProps, inputClass } from '../../lib/ui'
import AdminSkeleton from './AdminSkeleton'
import AdminList from './AdminList'
import AdminTable, { type AdminColumn } from './AdminTable'
import { AdminFilterBar, AdminField } from './AdminFilterBar'
import { AdminActions, adminActionClass } from './AdminActions'

const btn = adminActionClass
const plain = `${btn} text-ink border-line-strong`

const label = (n: NeighborhoodRef) =>
  `${neighborhoodLabel({ neighborhood_name: n.name, neighborhood_kind: n.kind })} · ${n.city}/${n.state}`

// Aba Bairros do painel: lista com busca, fronteiras de cada bairro e a junção de duplicados.
// Não cria nem renomeia bairros: eles nascem do CEP.
export default function NeighborhoodAdmin() {
  const [draft, setDraft] = useState('')
  const [query, setQuery] = useState('')
  const [items, setItems] = useState<AdminNeighborhood[] | null>(null)
  // Aviso da busca digitada (longa demais) e erro da carga da lista, que vem da API.
  const [error, setError] = useState('')
  const [loadError, setLoadError] = useState<unknown>(null)
  const [version, setVersion] = useState(0)
  const [allError, setAllError] = useState('')
  // Todos os bairros, para escolher o vizinho ou o bairro que sai (a busca só filtra a lista).
  const [all, setAll] = useState<AdminNeighborhood[]>([])

  useEffect(() => {
    const q = draft.trim()
    const length = [...q].length
    const timer = setTimeout(() => {
      if (length > MAX_QUERY) { setError(LONG_QUERY_MESSAGE); return }
      if (q && length < MIN_QUERY) { setError(''); return }
      setError('')
      setQuery(q)
    }, SEARCH_DELAY_MS)
    return () => clearTimeout(timer)
  }, [draft])

  useEffect(() => {
    let cancelled = false
    adminApi.neighborhoods(query || undefined)
      .then(r => { if (!cancelled) { setItems(r); setError(''); setLoadError(null); if (!query) { setAll(r); setAllError('') } } })
      .catch(err => { if (!cancelled) { setItems([]); setLoadError(err ?? new Error()) } })
    return () => { cancelled = true }
  }, [query, version])

  // As opções de escolha vêm da lista completa; com busca ativa, busca-se ela uma vez.
  useEffect(() => {
    if (!query) return
    let cancelled = false
    adminApi.neighborhoods()
      .then(r => { if (!cancelled) { setAll(r); setAllError('') } })
      .catch(() => { if (!cancelled) setAllError('Não foi possível carregar a lista de bairros para escolher o vizinho ou o bairro que sai.') })
    return () => { cancelled = true }
  }, [query, version])

  // Painel aberto e aviso de cada bairro: a linha da tabela não tem estado próprio.
  const [panels, setPanels] = useState<Record<string, Panel>>({})
  const [notices, setNotices] = useState<Record<string, string>>({})
  const togglePanel = (id: string, p: Exclude<Panel, null>) =>
    setPanels(cur => ({ ...cur, [id]: cur[id] === p ? null : p }))
  const reload = () => setVersion(v => v + 1)

  const list = { items: items ?? [], loading: !items, error: loadError, hasMore: false, loadMore: () => undefined }
  const queryError = error === LONG_QUERY_MESSAGE ? error : ''

  const title = (n: AdminNeighborhood) => neighborhoodLabel({ neighborhood_name: n.name, neighborhood_kind: n.kind })
  const kindBadge = (n: AdminNeighborhood) => (
    <span className="text-xs text-ink-muted bg-canvas rounded-full px-2 py-0.5">{n.kind === 'cidade' ? 'Cidade toda' : 'Bairro'}</span>
  )
  const counts = (n: AdminNeighborhood) =>
    `${n.users} ${n.users === 1 ? 'usuário' : 'usuários'} · ${n.active_listings} ${n.active_listings === 1 ? 'anúncio ativo' : 'anúncios ativos'} · ${n.borders} ${n.borders === 1 ? 'fronteira' : 'fronteiras'}`
  const actions = (n: AdminNeighborhood) => (
    <AdminActions label={`Ações para ${title(n)}`}>
      <button type="button" aria-expanded={panels[n.id] === 'borders'} onClick={() => togglePanel(n.id, 'borders')} className={plain}>
        Fronteiras
      </button>
      <button type="button" aria-expanded={panels[n.id] === 'merge'} onClick={() => togglePanel(n.id, 'merge')} className={plain}>
        Juntar bairros
      </button>
    </AdminActions>
  )

  const columns: AdminColumn<AdminNeighborhood>[] = [
    { key: 'name', header: 'Bairro', cell: n => <span className="font-semibold text-ink">{title(n)}</span> },
    { key: 'kind', header: 'Tipo', cell: kindBadge },
    { key: 'city', header: 'Cidade', cell: n => `${n.city}/${n.state}` },
    { key: 'users', header: 'Usuários', cell: n => `${n.users} ${n.users === 1 ? 'usuário' : 'usuários'}` },
    { key: 'listings', header: 'Anúncios ativos', cell: n => `${n.active_listings} ${n.active_listings === 1 ? 'anúncio ativo' : 'anúncios ativos'}` },
    { key: 'borders', header: 'Fronteiras', cell: n => `${n.borders} ${n.borders === 1 ? 'fronteira' : 'fronteiras'}` },
    { key: 'actions', header: 'Ações', srOnlyHeader: true, cell: actions },
  ]

  const renderCard = (n: AdminNeighborhood) => (
    <>
      <div className="flex items-start justify-between gap-2">
        <span className="font-semibold text-ink">{title(n)}</span>
        {kindBadge(n)}
      </div>
      <p className="text-sm text-ink-muted">{n.city}/{n.state}</p>
      <p className="text-sm text-ink-muted">{counts(n)}</p>
      {actions(n)}
    </>
  )

  const expanded = (n: AdminNeighborhood) => {
    const panel = panels[n.id]
    const notice = notices[n.id]
    if (!panel && !notice) return null
    const others = all.filter(o => o.id !== n.id)
    // A junção só aceita bairros da mesma cidade, UF e tipo (cidade e UF sem caixa nem acento, como no backend).
    const mergeable = others.filter(o => fold(o.city) === fold(n.city) && fold(o.state) === fold(n.state) && o.kind === n.kind)
    return (
      <div className="space-y-2">
        {notice && <p role="status" className="text-sm text-success">{notice}</p>}
        {panel === 'borders' && <Borders item={n} others={others} onChanged={reload} />}
        {panel === 'merge' && (
          <Merge item={n} others={mergeable} onDone={m => {
            setPanels(cur => ({ ...cur, [n.id]: null }))
            setNotices(cur => ({ ...cur, [n.id]: mergeNotice(m) }))
            reload()
          }} />
        )}
      </div>
    )
  }

  return (
    <div className="space-y-3">
      <AdminFilterBar label="Buscar bairros">
        <AdminField label="Buscar" id="neighborhoods-q" message={queryError}>
          <input type="search" value={draft} placeholder="Nome do bairro ou da cidade"
            onChange={e => setDraft(e.target.value)} className={inputClass} {...errorProps('neighborhoods-q', queryError)} />
        </AdminField>
      </AdminFilterBar>
      {allError && <p role="alert" className="text-danger">{allError}</p>}
      {queryError ? null : (
        <AdminList list={list} empty="Nenhum bairro encontrado."
          loadingLabel="Carregando bairros" errorFallback="Não foi possível carregar os bairros.">
          <AdminTable caption="Bairros" columns={columns} rows={items ?? []} renderCard={renderCard} expanded={expanded} />
        </AdminList>
      )}
    </div>
  )
}

// fold repete a fold_text do banco (migration 000011): sem espaços nas pontas, caixa nem os acentos
// do português (só as vogais acentuadas e o ç; "ñ" e outros não são dobrados).
const FOLD_FROM = 'ÁÀÂÃÄÉÈÊËÍÌÎÏÓÒÔÕÖÚÙÛÜÇáàâãäéèêëíìîïóòôõöúùûüç'
const FOLD_TO = 'AAAAAEEEEIIIIOOOOOUUUUCaaaaaeeeeiiiiooooouuuuc'
const fold = (t: string) =>
  [...t.replace(/^ +| +$/g, '')].map(c => { const i = FOLD_FROM.indexOf(c); return i < 0 ? c : FOLD_TO[i] }).join('').toLowerCase()

type Panel = 'borders' | 'merge' | null

// Os números que a junção mudou de fato (a resposta do POST), não os da prévia.
const mergeNotice = (m: NeighborhoodMerge) =>
  `Juntado: ${m.users} ${m.users === 1 ? 'usuário' : 'usuários'}, ${m.listings} ${m.listings === 1 ? 'anúncio' : 'anúncios'}, ${m.borders_moved} ${m.borders_moved === 1 ? 'fronteira somada' : 'fronteiras somadas'}.`

function Borders({ item: n, others, onChanged }: { item: AdminNeighborhood; others: AdminNeighborhood[]; onChanged: () => void }) {
  const [list, setList] = useState<NeighborhoodRef[] | null>(null)
  const [failed, setFailed] = useState(false)
  const [version, setVersion] = useState(0)
  const [neighbor, setNeighbor] = useState('')
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    adminApi.borders(n.id)
      .then(r => { if (!cancelled) { setList(r); setFailed(false) } })
      .catch(() => { if (!cancelled) setFailed(true) })
    return () => { cancelled = true }
  }, [n.id, version])

  const run = async (call: () => Promise<void>, failure: string) => {
    setBusy(true)
    setError('')
    try {
      await call()
    } catch (err) {
      setError(apiErrorMessage(err, failure))
      setBusy(false)
      return
    }
    setBusy(false)
    setNeighbor('')
    setReason('')
    setVersion(v => v + 1)
    onChanged()
  }

  return (
    <div className="border-t border-black/10 pt-3 space-y-3 text-sm">
      <h4 className="font-medium text-ink">Fronteiras de {n.name}</h4>
      {failed && <p className="text-danger">Não foi possível carregar as fronteiras.</p>}
      {!list && !failed && <AdminSkeleton rows={2} label="Carregando fronteiras" />}
      {list && list.length === 0 && <p className="text-ink-muted">Sem fronteiras.</p>}
      {list && list.length > 0 && (
        <ul className="space-y-1">
          {list.map(b => (
            <li key={b.id} className="flex items-center justify-between gap-2">
              <span className="text-ink">{label(b)}</span>
              <button type="button" disabled={busy} aria-label={`Remover a fronteira com ${b.name}`}
                onClick={() => run(() => adminApi.removeBorder(n.id, b.id, ''), 'Não foi possível remover a fronteira.')}
                className={`${btn} text-danger border-danger`}>Remover</button>
            </li>
          ))}
        </ul>
      )}
      <label className="block">
        <span className="text-sm font-medium text-ink">Novo vizinho</span>
        <select value={neighbor} onChange={e => setNeighbor(e.target.value)} className={inputClass}>
          <option value="">Escolha um bairro</option>
          {others.map(o => <option key={o.id} value={o.id}>{label(o)}</option>)}
        </select>
      </label>
      <label className="block">
        <span className="text-sm font-medium text-ink">Nota (opcional)</span>
        <input value={reason} onChange={e => setReason(e.target.value)} className={inputClass} />
      </label>
      <button type="button" disabled={busy || neighbor === ''}
        onClick={() => run(() => adminApi.addBorder(n.id, neighbor, reason.trim()), 'Não foi possível adicionar a fronteira.')}
        className={plain}>Adicionar fronteira</button>
      {error && <p role="alert" className="text-danger">{error}</p>}
    </div>
  )
}

// Junta outro bairro neste: o que sai passa seus usuários, anúncios e fronteiras para este e é
// apagado. Mostra os números antes e só executa depois de confirmado.
function Merge({ item: n, others, onDone }: { item: AdminNeighborhood; others: NeighborhoodRef[]; onDone: (m: NeighborhoodMerge) => void }) {
  const [fromId, setFromId] = useState('')
  const [preview, setPreview] = useState<NeighborhoodMerge | null>(null)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const pick = (id: string) => { setFromId(id); setPreview(null); setError('') }

  const loadPreview = async () => {
    setBusy(true)
    setError('')
    try {
      setPreview(await adminApi.mergePreview(n.id, fromId))
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível calcular a prévia.'))
    }
    setBusy(false)
  }

  const confirm = async () => {
    setBusy(true)
    setError('')
    let done: NeighborhoodMerge
    try {
      done = await adminApi.merge(n.id, fromId, reason.trim())
    } catch (err) {
      setError(apiErrorMessage(err, 'Não foi possível juntar os bairros.'))
      setBusy(false)
      return
    }
    setBusy(false)
    onDone(done)
  }

  return (
    <div className="border-t border-black/10 pt-3 space-y-3 text-sm">
      <h4 className="font-medium text-ink">Juntar outro bairro em {n.name}</h4>
      <p className="text-xs text-ink-muted">O bairro escolhido sai: seus usuários, anúncios e fronteiras passam para {n.name} e ele é apagado.</p>
      <label className="block">
        <span className="text-sm font-medium text-ink">Bairro que sai</span>
        <select value={fromId} onChange={e => pick(e.target.value)} className={inputClass}>
          <option value="">Escolha um bairro</option>
          {others.map(o => <option key={o.id} value={o.id}>{label(o)}</option>)}
        </select>
      </label>
      {!preview && <button type="button" disabled={busy || fromId === ''} onClick={loadPreview} className={plain}>Ver prévia</button>}
      {preview && (
        <div role="group" aria-label="Prévia da junção" className="rounded-lg border border-black/10 bg-canvas p-3 space-y-2">
          <p className="font-medium text-ink">Juntar {preview.leaving.name} em {preview.keep.name}?</p>
          <ul className="text-ink list-disc pl-5">
            <li>{preview.users} {preview.users === 1 ? 'usuário passa' : 'usuários passam'} para {preview.keep.name}</li>
            <li>{preview.listings} {preview.listings === 1 ? 'anúncio passa' : 'anúncios passam'} para {preview.keep.name}</li>
            <li>{preview.borders_moved} {preview.borders_moved === 1 ? 'fronteira passa' : 'fronteiras passam'} para {preview.keep.name}</li>
            <li>{preview.borders_discarded} {preview.borders_discarded === 1 ? 'fronteira descartada' : 'fronteiras descartadas'} (repetidas)</li>
          </ul>
          <p className="text-ink">{preview.leaving.name} será apagado. Não dá para desfazer.</p>
          <label className="block">
            <span className="text-sm font-medium text-ink">Nota (opcional)</span>
            <input value={reason} onChange={e => setReason(e.target.value)} className={inputClass} />
          </label>
          <div className="flex gap-2">
            <button type="button" disabled={busy} onClick={confirm} className={`${btn} text-danger border-danger`}>
              Confirmar junção
            </button>
            <button type="button" disabled={busy} onClick={() => setPreview(null)} className={plain}>Cancelar</button>
          </div>
        </div>
      )}
      {error && <p role="alert" className="text-danger">{error}</p>}
    </div>
  )
}
