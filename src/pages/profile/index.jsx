import React, { useState } from 'react'
import Taro from '@tarojs/taro'
import { View, Text } from '@tarojs/components'
import { api, pageAccount, clearLogin, legal } from '../../api'
import {
  Page,
  Gate,
  Field,
  Select,
  Action,
  Grid,
  Status,
  usePage,
  run,
} from '../../ui'
export default function Profile() {
  const [user, setUser] = useState(null),
    [cfg, setConfig] = useState({ livePaymentsReady: false, villages: [] }),
    [tab, setTab] = useState('saved'),
    [edit, setEdit] = useState(false),
    [name, setName] = useState(''),
    [village, setVillage] = useState('')
  const { refresh, error } = usePage(async (alive) => {
    const [c, u] = await Promise.all([api('/config'), pageAccount('saved')])
    if (alive()) {
      setUser(u)
      setConfig(c)
      if (u) {
        Taro.setStorageSync('user', {
          id: u.id,
          name: u.name,
          village: u.village,
        })
        setName(u.name)
        setVillage(u.village)
      }
    }
  })
  const items = (tab === 'saved' ? user?.saved : user?.listings) || []
  return (
    <Page title="我的乡邻集" tone="purple">
      <Status error={error} retry={refresh} />
      {!user ? (
        <Gate refresh={refresh} />
      ) : (
        <View>
          <View className="sheet">
            <View className="space-between">
              <View>
                <View className="subtitle">{user.name}</View>
                <Text>{user.village}</Text>
              </View>
              <Text className="link" onClick={() => setEdit(!edit)}>
                编辑资料
              </Text>
            </View>
            {edit && (
              <View>
                <Field label="昵称" value={name} onChange={setName} />
                <Select
                  options={cfg.villages.slice(1)}
                  value={village}
                  onChange={setVillage}
                />
                <Action
                  onClick={run(async () => {
                    await api('/me', 'PUT', { name, village })
                    setEdit(false)
                    refresh()
                  })}
                >
                  保存资料
                </Action>
              </View>
            )}
          </View>
          {cfg.livePaymentsReady && (
            <Action
              plain
              onClick={() => Taro.navigateTo({ url: '/pages/seller/index' })}
            >
              卖家收款入驻
            </Action>
          )}
          <View className="profile-tabs">
            {[
              ['saved', '我的收藏'],
              ['listings', '我的发布'],
            ].map(([id, l]) => (
              <Text
                key={id}
                className={'chip ' + (tab === id ? 'chosen' : '')}
                onClick={() => setTab(id)}
              >
                {l}
              </Text>
            ))}
          </View>
          {items.length ? (
            <Grid items={items} />
          ) : (
            <View className="empty">
              {tab === 'saved'
                ? '收藏的好物会出现在这里。'
                : '你发布的闲置会出现在这里。'}
            </View>
          )}
          <View className="links">
            <Text onClick={run(legal)}>用户协议与隐私说明</Text>
            <Text
              onClick={run(async () => {
                await api('/auth/logout', 'POST', {})
                clearLogin()
                refresh()
              })}
            >
              退出登录
            </Text>
          </View>
        </View>
      )}
    </Page>
  )
}
