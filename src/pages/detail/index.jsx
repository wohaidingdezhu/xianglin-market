import React, { useState } from 'react'
import Taro, { useRouter, useShareAppMessage } from '@tarojs/taro'
import { View, Text, Image } from '@tarojs/components'
import { api, confirm, login, message, money, photo, tab } from '../../api'
import { useFavorites } from '../../useFavorites'
import { Page, Action, Status, Field, usePage, run } from '../../ui'
export default function Detail() {
  const id = useRouter().params.id
  const { favorites, favorite } = useFavorites()
  const saved = favorites.has(id)
  const [p, setProduct] = useState(null),
    [cfg, setConfig] = useState({ livePaymentsReady: false }),
    [busy, setBusy] = useState(false),
    [report, setReport] = useState(false),
    [reason, setReason] = useState('')
  const { error, refresh } = usePage(async (alive) => {
    const [v, c] = await Promise.all([
      api('/products/' + encodeURIComponent(id)),
      api('/config'),
    ])
    if (alive()) {
      setProduct(v)
      setConfig(c)
    }
  })
  useShareAppMessage(() => ({
    title: p?.title || '乡邻集',
    path: '/pages/detail/index?id=' + encodeURIComponent(id),
  }))
  const buy = run(async () => {
    if (busy) return
    setBusy(true)
    try {
      await login()
      if (
        await confirm(
          '预订这件闲置',
          cfg.livePaymentsReady
            ? '下单后在订单页使用微信支付。请和卖家约好自提。'
            : '本地体验会预订物品，模拟付款无实际扣款。',
        )
      ) {
        await api('/orders', 'POST', { productId: id })
        await tab('orders')
      }
    } finally {
      setBusy(false)
      refresh()
    }
  })
  return (
    <Page title="物品详情">
      <Status error={error} retry={refresh} />
      {p && (
        <View className="detail-grid">
          <Image className="detail-photo" src={photo(p)} mode="aspectFit" />
          <View className="sheet">
            <Text className="kicker">
              {p.village} / {p.area}
            </Text>
            <View className="heading">{p.title}</View>
            <View className="price">¥{money(p.price)}</View>
            <View className="facts">
              {p.condition}　·　{p.delivery}　·　{p.seller}
            </View>
            <View className="paragraph">{p.description}</View>
            {p.sample && <View className="note">示例物品 · 图片为示意图</View>}
            <View className="actions">
              <Action
                plain
                onClick={run(async () => {
                  await login()
                  Taro.setStorageSync('contact-product', id)
                  await tab('messages')
                })}
              >
                联系卖家
              </Action>
              <Action disabled={busy || p.status !== 'available'} onClick={buy}>
                {p.status === 'available'
                  ? '下单购买'
                  : p.status === 'reserved'
                    ? '已被预订'
                    : '已售出'}
              </Action>
            </View>
            <View className="links">
              <Text onClick={() => favorite(id, !saved)}>
                {saved ? '取消收藏' : '收藏物品'}
              </Text>
              <Text
                onClick={run(async () => {
                  await login()
                  setReport(!report)
                })}
              >
                举报物品
              </Text>
            </View>
            {report && (
              <View>
                <Field
                  label="举报原因"
                  value={reason}
                  onChange={setReason}
                  area
                />
                <Action
                  onClick={run(async () => {
                    await api('/reports', 'POST', { productId: id, reason })
                    setReport(false)
                    message('已记录举报')
                  })}
                >
                  提交举报
                </Action>
              </View>
            )}
          </View>
        </View>
      )}
    </Page>
  )
}
