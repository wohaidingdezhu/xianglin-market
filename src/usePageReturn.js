import { useRef } from 'react'
import { useDidHide, useDidShow } from '@tarojs/taro'

// 初次加载由 useEffect 负责。只在页面真正离开再返回时触发刷新。
export function usePageReturn(refresh) {
  const hidden = useRef(false)
  useDidHide(() => {
    hidden.current = true
  })
  useDidShow(() => {
    if (!hidden.current) return
    hidden.current = false
    refresh()
  })
}
