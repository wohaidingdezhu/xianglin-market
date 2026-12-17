import { useEffect, useRef, useState } from 'react'
import {
  DeskError,
  execute,
  explain,
  label,
  type Action,
  type Item,
} from './desk'

type Decision = { action: Action; item: Item | null }

const success = {
  approve: '商品已上架',
  reject: '商品已驳回',
  remove: '商品已下架',
  dismiss: '举报已处理',
  sync: '入驻状态已同步',
  refund: '已查询原退款单',
  reset: '已恢复演示数据',
}

export function useDecision(
  onChange: (action: Action) => void,
  onExpired: () => void,
) {
  const [decision, setDecision] = useState<Decision | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [toast, setToast] = useState('')
  const submitting = useRef(false)

  useEffect(() => {
    if (!toast) return
    const timer = setTimeout(() => setToast(''), 3000)
    return () => clearTimeout(timer)
  }, [toast])

  function open(action: Action, item: Item | null) {
    if (submitting.current) return
    // 确认框和提交请求使用同一份记录。即使排序改变，也不能误操作当前列表的第一项。
    setError('')
    setDecision({ action, item })
  }

  async function submit(reason: string) {
    // ref 在当前事件内就会改变，避免 React 更新按钮之前重复提交。
    if (!decision || submitting.current) return
    submitting.current = true
    setBusy(true)
    setError('')
    const { action, item } = decision
    try {
      const result = await execute(action, item, reason)
      const status =
        action === 'refund' || action === 'sync' ? result.status : ''
      setToast(success[action] + (status ? ' · ' + label(status) : ''))
      setDecision(null)
      onChange(action)
    } catch (e) {
      if (e instanceof DeskError && e.status === 401) onExpired()
      else if (e instanceof DeskError && e.status === 409) {
        // 例如买家刚下单，原来的下架确认已经失效。以服务端新库存为准。
        setDecision(null)
        setToast(e.message)
        onChange(action)
      } else setError(explain(e))
    } finally {
      submitting.current = false
      setBusy(false)
    }
  }

  return {
    decision,
    busy,
    error,
    toast,
    open,
    submit,
    close: () => !submitting.current && setDecision(null),
  }
}
