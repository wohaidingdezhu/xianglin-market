import React, { useState } from 'react'
import Taro from '@tarojs/taro'
import { useMarketFeed } from './useMarketFeed'
import { View, Text, Input, ScrollView } from '@tarojs/components'
import { town, tab } from '../../api'
import { useFavorites } from '../../useFavorites'
import { Select, Status, Grid, Action } from '../../ui'
const sorts = [
  ['recommend', '推荐'],
  ['latest', '最新'],
  ['price', '低价'],
]
export default function Home() {
  const [sort, setSort] = useState('recommend'),
    [village, setVillage] = useState(town),
    [category, setCategory] = useState('all'),
    [input, setInput] = useState(''),
    [q, setQ] = useState('')
  const { config, items, cursor, busy, error, more, retry } = useMarketFeed({
    sort,
    village,
    category,
    q,
  })
  const { favorites, favorite } = useFavorites()
  const filtered = q || category !== 'all' || village !== '全部乡镇'
  return (
    <View className="page home">
      <View className="mast">
        <View className="wordmark">
          <View className="shop-mark">
            <View />
            <View />
            <View />
          </View>
          <Text>乡邻集</Text>
        </View>
        <Select
          options={config.villages}
          value={village}
          onChange={(v) => {
            Taro.setStorageSync('market-town', v)
            setVillage(v)
          }}
          label={'⌖ ' + village}
        />
      </View>
      <View className="search">
        <Text className="glass" />
        <Input
          className="search-input"
          value={input}
          placeholder="搜农具、家电、自行车…"
          confirmType="search"
          onInput={(e) => {
            setInput(e.detail.value)
            if (!e.detail.value) setQ('')
          }}
          onConfirm={(e) => setQ(e.detail.value.trim())}
        />
        <Text className="search-go" onClick={() => setQ(input.trim())}>
          搜索
        </Text>
      </View>
      <ScrollView scrollX className="category-scroll">
        <View className="chips">
          {config.categories.map((c) => (
            <Text
              key={c.id}
              className={'chip ' + (category === c.id ? 'chosen' : '')}
              onClick={() => setCategory(c.id)}
            >
              {c.id === 'all' ? '全部' : c.name}
            </Text>
          ))}
        </View>
      </ScrollView>
      <View className="feed-head">
        <View className="heading">乡邻在卖</View>
        <View className="sorts">
          {sorts.map(([id, label]) => (
            <Text
              key={id}
              className={sort === id ? 'current' : ''}
              onClick={() => setSort(id)}
            >
              {label}
            </Text>
          ))}
        </View>
      </View>
      <Status error={error} retry={retry} />
      <Grid items={items} favorites={favorites} onFavorite={favorite} />
      {busy && <View className="status">正在找好物…</View>}
      {!busy && !error && !items.length && (
        <View className="empty">
          <View className="subtitle">
            {filtered ? '这里还没有匹配的闲置' : '集市等着第一件闲置'}
          </View>
          <Action
            plain
            onClick={() => {
              if (filtered) {
                setQ('')
                setInput('')
                setCategory('all')
                setVillage('全部乡镇')
                Taro.setStorageSync('market-town', '全部乡镇')
              } else tab('publish')
            }}
          >
            {filtered ? '查看全部乡镇的闲置' : '发布第一件'}
          </Action>
        </View>
      )}
      {!!cursor && !busy && (
        <Action plain onClick={more}>
          再逛一页
        </Action>
      )}
    </View>
  )
}
