import React, { useEffect, useState } from 'react'
import Taro from '@tarojs/taro'
import { usePageReturn } from './usePageReturn'
import {
  View,
  Text,
  Image,
  Button,
  Picker,
  Input,
  Textarea,
} from '@tarojs/components'
import { photo, money, detail, login, legal, message } from './api'

export function usePage(load, selection) {
  const [version, setVersion] = useState(0),
    [error, setError] = useState('')
  const refresh = () => setVersion((x) => x + 1)
  usePageReturn(refresh)
  useEffect(() => {
    let active = true
    setError('')
    load(() => active).catch((e) => {
      if (active) setError(e.message || '加载失败')
    })
    return () => {
      active = false
    }
  }, [version, selection])
  return { refresh, error }
}
export function run(fn) {
  return async () => {
    try {
      await fn()
    } catch (e) {
      message(e.message || e.errMsg || '操作未完成')
    }
  }
}
export function Action({ children, onClick, plain = false, disabled = false }) {
  return (
    <Button
      className={'act ' + (plain ? 'plain' : '')}
      onClick={onClick}
      disabled={disabled}
    >
      {children}
    </Button>
  )
}
export function Status({ error, retry }) {
  return error ? (
    <View className="status" onClick={retry}>
      {error} · 点此重试
    </View>
  ) : null
}
export function Gate({ refresh }) {
  return (
    <View className="sheet">
      <View className="subtitle">登录后查看</View>
      <Action
        onClick={run(async () => {
          await login()
          refresh()
        })}
      >
        登录乡邻集
      </Action>
      <Text className="link" onClick={run(legal)}>
        用户协议与隐私说明
      </Text>
    </View>
  )
}
export function Page({ title, tone = '', children }) {
  return (
    <View className={'page ' + tone}>
      <View className="page-head">
        <Text className="tiny-brand">乡 邻 集</Text>
        <View className="heading">{title}</View>
      </View>
      {children}
    </View>
  )
}
export function Select({ options, value, onChange, label = '' }) {
  const i = Math.max(0, options.indexOf(value))
  return (
    <Picker
      mode="selector"
      range={options}
      value={i}
      onChange={(e) => onChange(options[Number(e.detail.value)])}
    >
      <View className="select">{label || value} ﹀</View>
    </Picker>
  )
}
export function Field({
  label,
  value,
  onChange,
  placeholder = '',
  area = false,
  type = /** @type {'text' | 'digit'} */ ('text'),
  max = 1000,
}) {
  const C = area ? Textarea : Input
  return (
    <View className="field">
      <Text>{label}</Text>
      <C
        className="entry"
        value={value}
        type={type}
        maxlength={max}
        placeholder={placeholder}
        onInput={(e) => onChange(e.detail.value)}
      />
    </View>
  )
}
export function Card({ p, saved, onFavorite }) {
  const unavailable = {
    pending_review: '上架审核中',
    rejected: '未通过上架审核',
    paused: '已暂停展示，请在卖家收款入驻页同步进度',
  }[p.status]
  return (
    <View
      className="card"
      onClick={() => {
        if (p.status === 'rejected' && p.reviewReason) {
          Taro.showModal({
            title: '审核未通过',
            content: p.reviewReason,
            showCancel: false,
          })
          return
        }
        if (unavailable) message(unavailable)
        else detail(p.id)
      }}
    >
      <View className="picture">
        <Image lazyLoad className="cover" src={photo(p)} mode="aspectFill" />
        {onFavorite && (
          <Button
            className={'save-card ' + (saved ? 'is-saved' : '')}
            ariaLabel={saved ? '取消收藏' : '收藏物品'}
            onClick={(e) => {
              e.stopPropagation()
              onFavorite(p.id, !saved)
            }}
          >
            <Text>{saved ? '♥' : '♡'}</Text>
          </Button>
        )}
        <Text className="condition">
          {{
            pending_review: '上架审核中',
            rejected: p.reviewReason ? '未通过 · 查看原因' : '审核未通过',
            paused: '暂停展示',
            reserved: '已预订',
            sold: '已售出',
          }[p.status] || p.condition}
        </Text>
      </View>
      <View className="card-body">
        <View className="card-title">{p.title}</View>
        <View className="price-line">
          <Text className="price">
            <Text className="yen">¥</Text>
            {money(p.price)}
          </Text>
          {p.original > p.price && (
            <Text className="original">¥{money(p.original)}</Text>
          )}
        </View>
        <View className="card-meta">
          <Text>{p.area || p.village}</Text>
          <Text>{p.sample ? '示例' : p.seller}</Text>
        </View>
      </View>
    </View>
  )
}
export function Grid({ items, favorites = undefined, onFavorite = undefined }) {
  return (
    <View className="grid">
      {items.map((p) => (
        <Card
          key={p.id}
          p={p}
          saved={favorites?.has(p.id)}
          onFavorite={onFavorite}
        />
      ))}
    </View>
  )
}
