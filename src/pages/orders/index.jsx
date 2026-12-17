import React, { useState } from 'react'
import Taro from '@tarojs/taro'
import { View, Text, Image } from '@tarojs/components'
import { api, confirm, pay, photo, money, weapp } from '../../api'
import { Page, Action, Status, Gate, run, usePage } from '../../ui'
const labels = {
  pay: '模拟付款',
  wechatPay: '微信支付',
  cancel: '取消预订',
  demoDeliver: '模拟卖家交付',
  deliver: '确认交付',
  confirm: '确认收货',
  refund: '申请全额退款',
  refundDelivered: '申请全额退款',
  demoRefund: '模拟同意退款',
  approveRefund: '同意退款',
  declineRefund: '拒绝退款',
  refresh: '同步微信状态',
}
// 本地只决定显示哪些按钮。Go 的 owned 和 action 仍须校验订单归属、角色及当前状态。
function actions(o) {
  const demo = o.paymentMode !== 'wechat'
  if (o.role === 'seller')
    return (
      {
        paid: ['deliver'],
        refund_requested: demo
          ? ['approveRefund']
          : ['declineRefund', 'approveRefund'],
      }[o.status] || []
    )
  return (
    {
      pending: ['cancel', demo ? 'pay' : 'wechatPay'],
      paid: demo ? ['refund', 'demoDeliver'] : ['refund'],
      delivered: [demo ? 'refundDelivered' : 'refund', 'confirm'],
      completed: demo ? [] : ['refund'],
      refund_requested: demo ? ['demoRefund'] : [],
    }[o.status] || []
  )
}
export default function Orders() {
  const [list, setList] = useState([]),
    [user, setUser] = useState(null),
    [busy, setBusy] = useState(false)
  const { error, refresh } = usePage(async (alive) => {
    const token = Taro.getStorageSync('token'),
      v = token ? await api('/orders') : []
    if (alive()) {
      setList(v)
      setUser(token)
    }
  })
  const act = (o, id) =>
    run(async () => {
      if (busy) return
      setBusy(true)
      try {
        if (id === 'wechatPay') {
          await pay(o)
          return
        }
        if (
          id !== 'refresh' &&
          !(await confirm(
            labels[id],
            o.paymentMode === 'wechat'
              ? '请核对物品交付与退款约定。订单结果将与微信同步。'
              : '本地体验操作，不产生实际扣款。',
          ))
        )
          return
        if (
          id === 'confirm' &&
          o.paymentMode === 'wechat' &&
          weapp &&
          typeof wx.openBusinessView === 'function'
        ) {
          await new Promise((resolve) =>
            wx.openBusinessView({
              businessType: 'weappOrderConfirm',
              extraData: { transaction_id: o.transactionId },
              complete: resolve,
            }),
          )
        }
        await api('/orders/' + o.id + '/actions', 'POST', { action: id })
      } finally {
        setBusy(false)
        refresh()
      }
    })
  return (
    <Page title="我的订单" tone="blue">
      <Status error={error} retry={refresh} />
      {!user ? (
        <Gate refresh={refresh} />
      ) : !list.length ? (
        <View className="empty">还没有订单，逛逛乡邻的闲置吧。</View>
      ) : (
        list.map((o) => (
          <View key={o.id} className="sheet">
            <View className="space-between">
              <Text className="kicker">
                {o.role === 'buyer' ? '我买到的' : '我卖出的'}
              </Text>
              <Text className="state">{o.statusText}</Text>
            </View>
            <View className="order-summary">
              <Image className="thumb" src={photo(o)} mode="aspectFill" />
              <View>
                <View className="subtitle">{o.title}</View>
                <View className="price">¥{money(o.amount)}</View>
              </View>
            </View>
            {!!o.fee && <Text>成交服务费 ¥{money(o.fee)}</Text>}
            <View className="actions">
              {actions(o)
                .concat(o.paymentMode === 'wechat' ? ['refresh'] : [])
                .map((id, i) => (
                  <Action
                    key={id}
                    plain={i === 0}
                    disabled={busy}
                    onClick={act(o, id)}
                  >
                    {labels[id]}
                  </Action>
                ))}
            </View>
          </View>
        ))
      )}
    </Page>
  )
}
