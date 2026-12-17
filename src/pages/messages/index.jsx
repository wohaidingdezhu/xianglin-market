import React, { useState } from 'react'
import Taro, { useDidShow } from '@tarojs/taro'
import { View, Text } from '@tarojs/components'
import { api } from '../../api'
import { Page, Action, Gate, Status, Field, usePage, run } from '../../ui'

function historyPath(chat, before = '') {
  return (
    '/messages?view=chat&productId=' +
    encodeURIComponent(chat.id) +
    '&peerId=' +
    encodeURIComponent(chat.peer) +
    '&before=' +
    encodeURIComponent(before)
  )
}

export default function Messages() {
  const [user, setUser] = useState(null),
    [page, setPage] = useState(null),
    [chat, setChat] = useState(null),
    [draft, setDraft] = useState(''),
    [busy, setBusy] = useState(false)

  const open = (next) => {
    setChat(next)
    setDraft('')
    setPage(null)
  }

  useDidShow(() => {
    const id = Taro.getStorageSync('contact-product')
    if (id) {
      Taro.removeStorageSync('contact-product')
      open({ id, peer: '' })
    } else if (user !== Taro.getStorageSync('token')) {
      open(null)
    }
  })

  const { refresh, error } = usePage(async (alive) => {
    const token = Taro.getStorageSync('token')
    setUser(token)
    if (!token) {
      setPage(null)
      return
    }
    try {
      const data = chat
        ? await api(historyPath(chat))
        : { items: await api('/messages?view=threads') }
      if (alive()) setPage(data)
    } catch (e) {
      if (!alive()) return
      if (e.status !== 401) throw e
      setUser(null)
      open(null)
    }
  }, chat)

  const earlier = run(async () => {
    if (busy || !page?.before) return
    setBusy(true)
    try {
      const data = await api(historyPath(chat, page.before))
      setPage((current) =>
        current === page
          ? { items: data.items.concat(page.items), before: data.before }
          : current,
      )
    } finally {
      setBusy(false)
    }
  })
  const send = run(async () => {
    if (busy || !draft.trim()) return
    setBusy(true)
    try {
      const sent = await api('/messages', 'POST', {
        productId: chat.id,
        receiverId: chat.peer,
        text: draft,
      })
      setDraft((value) => (value === draft ? '' : value))
      setPage((current) =>
        current && current === page
          ? { ...current, items: current.items.concat(sent) }
          : current,
      )
    } finally {
      setBusy(false)
    }
  })
  const list = page?.items || []
  return (
    <Page title="乡邻消息" tone="blue">
      <Status error={error} retry={refresh} />
      {!user ? (
        <Gate refresh={refresh} />
      ) : chat ? (
        <View className="sheet">
          <Text className="link" onClick={() => open(null)}>
            ‹ 全部会话
          </Text>
          <View className="subtitle">{list[0]?.title || '咨询这件闲置'}</View>
          {page?.before && (
            <Action plain disabled={busy} onClick={earlier}>
              查看更早的消息
            </Action>
          )}
          {list.map((m) => (
            <View key={m.id} className={'bubble ' + (m.mine ? 'mine' : '')}>
              <Text className="kicker">{m.mine ? '我' : m.sender}</Text>
              <View>{m.text}</View>
            </View>
          ))}
          <Field
            label="给乡邻留言"
            placeholder="问问成色或自提时间"
            value={draft}
            onChange={setDraft}
            max={500}
          />
          <Action disabled={!page || busy || !draft.trim()} onClick={send}>
            发送
          </Action>
        </View>
      ) : list.length ? (
        <View className="sheet">
          {list.map((m) => (
            <View
              className="list-row"
              key={m.productId + '|' + m.peerId}
              onClick={() => open({ id: m.productId, peer: m.peerId })}
            >
              <View className="subtitle">{m.title}</View>
              <Text>
                {m.mine ? '我' : m.sender} · {m.text}
              </Text>
            </View>
          ))}
        </View>
      ) : page ? (
        <View className="empty">
          还没有消息。看到想买的物品，可以先联系卖家。
        </View>
      ) : null}
    </Page>
  )
}
