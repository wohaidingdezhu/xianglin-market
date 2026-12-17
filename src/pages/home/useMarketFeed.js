import { useEffect, useRef, useState } from 'react'
import Taro, { usePullDownRefresh, useReachBottom } from '@tarojs/taro'
import { api } from '../../api'
import { usePageReturn } from '../../usePageReturn'

// 仅在原查询仍有效时复用列表。游标在服务端保留 10 分钟，提前 1 分钟重新取首屏。
const reuseWindow = 9 * 60 * 1000

export function useMarketFeed({ sort, village, category, q }) {
  const [config, setConfig] = useState({ categories: [], villages: [] })
  const [items, setItems] = useState([])
  const [cursor, setCursor] = useState('')
  const [busy, setBusy] = useState(true)
  const [error, setError] = useState('')
  const [retryPage, setRetryPage] = useState(false)
  const [version, update] = useState(0)
  const generation = useRef(0)
  const paging = useRef(false)
  const configRequest = useRef(null)
  const last = useRef(null)
  const refresh = () => update((n) => n + 1)
  const reload = () => {
    if (last.current) last.current.version = ''
    refresh()
  }
  usePageReturn(refresh)
  usePullDownRefresh(reload)

  useEffect(() => {
    // 先搜“椅子”再搜“自行车”，前一次请求可能更晚返回。只有最新一轮能改动列表。
    const id = ++generation.current
    paging.current = false
    setBusy(true)
    setRetryPage(false)
    setError('')
    const near = Taro.getStorageSync('user')?.village || ''
    const params = Object.entries({ sort, village, category, q, near })
      .map(([k, v]) => k + '=' + encodeURIComponent(v))
      .join('&')
    if (last.current?.params !== params) {
      last.current = null
      setItems([])
      setCursor('')
    }
    const previous = last.current
    // version 用来判断首屏是否变化。cursor 只用来接着读当前排序的下一页。
    // 收到 unchanged 时保留现有各页和游标，不会把用户送回第一屏。
    const check =
      previous?.version && Date.now() - previous.time < reuseWindow
        ? '&ifVersion=' + encodeURIComponent(previous.version)
        : ''
    if (!configRequest.current) {
      configRequest.current = api('/config').catch((e) => {
        configRequest.current = null
        throw e
      })
    }
    Promise.all([api('/feed?' + params + check), configRequest.current])
      .then(([feed, c]) => {
        if (id !== generation.current) return
        setConfig(c)
        if (!feed.unchanged) {
          last.current = { params, version: feed.version, time: Date.now() }
          setItems(feed.items)
          setCursor(feed.nextCursor)
        }
      })
      .catch((e) => {
        if (id === generation.current) setError(e.message || '集市连接失败')
      })
      .finally(() => {
        if (id === generation.current) {
          setBusy(false)
          Taro.stopPullDownRefresh()
        }
      })
    return () => {
      generation.current++
    }
  }, [sort, village, category, q, version])

  const more = async () => {
    if (!cursor || busy || paging.current) return
    const id = generation.current
    // 快速连续触底时，React 可能还没更新 busy，先用 ref 同步挡住重复翻页。
    paging.current = true
    setBusy(true)
    setError('')
    setRetryPage(false)
    try {
      const page = await api('/feed?cursor=' + encodeURIComponent(cursor))
      if (id === generation.current) {
        setItems((a) => a.concat(page.items))
        setCursor(page.nextCursor)
      }
    } catch (e) {
      if (id === generation.current) {
        if (e.status === 410) reload()
        else {
          setRetryPage(true)
          setError(e.message || '加载失败')
        }
      }
    } finally {
      if (id === generation.current) {
        setBusy(false)
        paging.current = false
      }
    }
  }
  useReachBottom(more)
  return {
    config,
    items,
    cursor,
    busy,
    error,
    more,
    retry: retryPage ? more : reload,
  }
}
