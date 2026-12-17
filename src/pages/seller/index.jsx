import React, { useState } from 'react'
import Taro from '@tarojs/taro'
import { View, Text } from '@tarojs/components'
import { api, login, confirm } from '../../api'
import { Page, Status, Action, run, usePage } from '../../ui'
const states = {
  not_started: '尚未申请',
  requested: '待运营联系',
  submitting: '资料提交中',
  submitted: '微信审核中',
  sign: '待微信签约',
  verify: '待账户验证',
  approved: '已开通收款',
  rejected: '资料需补充',
  blocked: '收款资格受限',
}
export default function Seller() {
  const [info, setInfo] = useState(null),
    [support, setSupport] = useState(''),
    [busy, setBusy] = useState(false)
  const { error, refresh } = usePage(async (alive) => {
    await login()
    const [v, c] = await Promise.all([
      api('/seller/onboarding'),
      api('/config'),
    ])
    if (alive()) {
      setInfo(v)
      setSupport(c.support)
    }
  })
  const update = (sync) =>
    run(async () => {
      if (busy) return
      if (
        !sync &&
        !(await confirm(
          '申请卖家收款',
          '登记后凭申请编号联系运营核验资料，再通过微信完成签约。',
        ))
      )
        return
      setBusy(true)
      try {
        setInfo(
          await api(
            '/seller/onboarding' + (sync ? '/refresh' : ''),
            'POST',
            {},
          ),
        )
      } finally {
        setBusy(false)
      }
    })
  return (
    <Page title="卖家收款入驻" tone="purple">
      <Status error={error} retry={refresh} />
      {info && (
        <View className="sheet">
          <View className="subtitle">{states[info.status]}</View>
          <View className="paragraph">
            提交申请后，联系平台核验主体资料。完成微信审核与签约即可开通商品收款。
          </View>
          {!!support && <Text>平台客服　{support}</Text>}
          {['code', 'signUrl', 'verificationUrl']
            .filter((k) => info[k])
            .map((k) => (
              <Action
                key={k}
                plain
                onClick={() => Taro.setClipboardData({ data: info[k] })}
              >
                复制
                {
                  {
                    code: '申请编号',
                    signUrl: '微信签约链接',
                    verificationUrl: '账户验证链接',
                  }[k]
                }
              </Action>
            ))}
          <Action disabled={busy} onClick={update(!!info.code)}>
            {info.code ? '同步申请进度' : '登记收款申请'}
          </Action>
        </View>
      )}
    </Page>
  )
}
