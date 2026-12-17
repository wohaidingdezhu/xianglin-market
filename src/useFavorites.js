import { useRef, useState } from 'react'
import Taro, { useDidShow } from '@tarojs/taro'
import { api, login, message } from './api'

// 首页和详情都提交明确的收藏状态，避免重试时把结果反向切换。
export function useFavorites() {
  const favoriteRevision = useRef(0)
  const favoriteBusy = useRef(false)
  const [favorites, setFavorites] = useState(new Set())
  useDidShow(() => {
    if (favoriteBusy.current) return
    const revision = ++favoriteRevision.current
    if (!Taro.getStorageSync('token')) {
      setFavorites(new Set())
      return
    }
    api('/favorites')
      .then((r) => {
        if (revision === favoriteRevision.current) setFavorites(new Set(r.ids))
      })
      .catch((e) => {
        if (e.status === 401 && revision === favoriteRevision.current)
          setFavorites(new Set())
      })
  })
  const favorite = async (id, saved) => {
    if (favoriteBusy.current) return
    favoriteBusy.current = true
    ++favoriteRevision.current
    try {
      let ids
      if (!Taro.getStorageSync('token')) {
        await login()
        ids = (await api('/favorites')).ids
      }
      await api('/favorites', 'PUT', { productId: id, saved })
      setFavorites((old) => {
        const next = new Set(ids || old)
        if (saved) next.add(id)
        else next.delete(id)
        return next
      })
      message(saved ? '已加入我的收藏' : '已取消收藏')
    } catch (e) {
      message(e.message || '收藏未完成，请重试')
    } finally {
      favoriteBusy.current = false
    }
  }
  return { favorites, favorite }
}
