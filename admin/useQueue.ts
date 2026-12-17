import { useEffect, useRef, useState } from 'react'
import {
  DeskError,
  request,
  explain,
  type Page,
  type Filter,
  type Section,
} from './desk'

interface Query {
  section: Section
  filter: Filter
  search: string
  page: number
}

const initial: Query = {
  section: 'products',
  filter: 'todo',
  search: '',
  page: 1,
}

// 列表请求只负责读。登录失效由外层处理，审核和退款查询交给 useDecision。
export function useQueue(onExpired: () => void) {
  const [query, setQuery] = useState(initial)
  const [needle, setNeedle] = useState('')
  const [data, setData] = useState<Page | null>(null)
  const [selected, select] = useState('')
  const [fetching, setFetching] = useState(true)
  const [updated, setUpdated] = useState('')
  const [error, setError] = useState('')
  const active = useRef<AbortController | null>(null)
  const { section, filter, search } = query
  const waiting = needle.trim() !== search
  // 处理最后一条记录后，服务端会把越界页码调回最后一页，避免再请求一次。
  const page = data?.page ?? 1
  const current =
    data?.items.find((item) => item.id === selected) ?? data?.items[0]

  function load(next: Query, keepSelection = false) {
    active.current?.abort()
    setFetching(true)
    setError('')
    if (!keepSelection) select('')
    setQuery(next)
  }

  function choose(next: Section, tab: Filter = 'todo') {
    setNeedle('')
    // 切换业务类型时不能用新标签解释旧数据，导航上的待办总数可以保留。
    setData((last) => last && { ...last, items: [], total: 0, page: 1 })
    load({ ...initial, section: next, filter: tab })
  }

  useEffect(() => {
    if (!waiting) return
    // 输入框即时更新，等用户停止输入再发请求，并从第一页开始搜索。
    const timer = setTimeout(
      () => load({ ...query, page: 1, search: needle.trim() }),
      240,
    )
    return () => clearTimeout(timer)
  }, [needle, query, waiting])

  useEffect(() => {
    const controller = new AbortController()
    active.current = controller
    const { signal } = controller
    const params = new URLSearchParams({
      section: query.section,
      filter: query.filter,
      q: query.search,
      page: String(query.page),
    })
    request<Page>('dashboard?' + params, 'GET', undefined, signal)
      .then((result) => {
        if (signal.aborted) return
        setData(result)
        select((id) => (result.items.some((row) => row.id === id) ? id : ''))
        setUpdated(new Date().toLocaleTimeString('zh-CN', { hour12: false }))
      })
      .catch((e) => {
        if (signal.aborted) return
        if (e instanceof DeskError && e.status === 401) onExpired()
        else setError(explain(e))
      })
      .finally(() => {
        // 旧请求的 finally 也会执行，不能提前解锁下一次请求的操作按钮。
        if (!signal.aborted) setFetching(false)
      })
    return () => controller.abort()
  }, [query, onExpired])

  return {
    section,
    filter,
    needle,
    setNeedle,
    page,
    data,
    error,
    updated,
    current,
    select,
    loading: fetching || waiting,
    detail: Boolean(selected),
    turnPage: (page: number) => load({ ...query, page }),
    refresh: () => load({ ...query, page }, true),
    choose,
  }
}
