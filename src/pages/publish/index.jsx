import React, { useState } from 'react'
import Taro from '@tarojs/taro'
import { View, Text, Image } from '@tarojs/components'
import { api, pageAccount, uploadPhoto, photo, tab } from '../../api'
import {
  Page,
  Gate,
  Field,
  Select,
  Status,
  Action,
  run,
  usePage,
} from '../../ui'
const conditions = ['九成新', '八成新', '正常使用', '需维修']
const empty = {
  title: '',
  description: '',
  area: '',
  price: '',
  condition: '九成新',
  image: '',
  category: '',
  village: '',
}
export default function Publish() {
  const [cfg, setConfig] = useState(null),
    [user, setUser] = useState(null),
    [form, setForm] = useState(empty),
    [busy, setBusy] = useState(false)
  const { refresh, error } = usePage(async (alive) => {
    const [c, u] = await Promise.all([api('/config'), pageAccount()])
    if (alive()) {
      setConfig(c)
      setUser(u)
    }
  })
  const field = (k) => (v) => setForm((f) => ({ ...f, [k]: v }))
  const cats = cfg?.categories.filter((x) => x.id !== 'all') || [],
    category = form.category || cats[0]?.name,
    village = form.village || user?.village
  const submit = run(async () => {
    if (busy) return
    setBusy(true)
    try {
      if (!/^\d+(\.\d{1,2})?$/.test(form.price))
        throw Error('请填写正确价格，最多两位小数')
      if (!form.image) throw Error('请先添加物品图片')
      const p = await api('/products', 'POST', {
        ...form,
        price: Math.round(Number(form.price) * 100),
        category: cats.find((c) => c.name === category)?.id,
        village,
      })
      setForm(empty)
      await Taro.showModal({
        title: p.status === 'available' ? '已上架' : '已提交审核',
        content:
          p.status === 'available'
            ? '乡邻打开集市就能看到这件物品。'
            : '审核通过后会进入首页商品流。',
        showCancel: false,
      })
      await tab('home')
    } finally {
      setBusy(false)
    }
  })
  return (
    <Page title="发布闲置" tone="publish">
      <Status error={error} retry={refresh} />
      {!user ? (
        <Gate refresh={refresh} />
      ) : (
        <View className="sheet editor">
          <View className="subtitle">物品实拍</View>
          {!!form.image && (
            <Image
              mode="aspectFit"
              className="upload-preview"
              src={photo({
                image: form.image,
                imageUrl: form.image.startsWith('upload-')
                  ? '/uploads/' + form.image
                  : undefined,
              })}
            />
          )}
          <Action
            plain
            onClick={run(async () => field('image')(await uploadPhoto()))}
          >
            选择实拍图
          </Action>
          {!cfg.livePaymentsReady && (
            <Select
              label="体验用示意图"
              options={[
                '自行车',
                '木椅',
                '相机',
                '洗衣机',
                '农具',
                '台灯',
                '推车',
                '花盆',
              ]}
              value={''}
              onChange={(v) =>
                field('image')(
                  {
                    自行车: 'bike',
                    木椅: 'chair',
                    相机: 'camera',
                    洗衣机: 'washer',
                    农具: 'tools',
                    台灯: 'lamp',
                    推车: 'stroller',
                    花盆: 'pot',
                  }[v],
                )
              }
            />
          )}
          <Field
            label="物品名称"
            placeholder="例如：实木靠背椅一把"
            value={form.title}
            onChange={field('title')}
            max={40}
          />
          <Field
            label="成色与使用情况"
            placeholder="写明使用年限、功能和瑕疵，至少 10 个字"
            value={form.description}
            onChange={field('description')}
            area
          />
          <Field
            label="售价（元）"
            type="digit"
            value={form.price}
            onChange={field('price')}
          />
          <View className="form-row">
            <Text>分类</Text>
            <Select
              value={category}
              options={cats.map((c) => c.name)}
              onChange={field('category')}
            />
          </View>
          <View className="form-row">
            <Text>成色</Text>
            <Select
              value={form.condition}
              options={conditions}
              onChange={field('condition')}
            />
          </View>
          <View className="form-row">
            <Text>所在乡镇</Text>
            <Select
              value={village}
              options={cfg.villages.slice(1)}
              onChange={field('village')}
            />
          </View>
          <Field
            label="所在村"
            placeholder="只填村名"
            value={form.area}
            onChange={field('area')}
            max={30}
          />
          <Action onClick={submit} disabled={busy}>
            {cfg.livePaymentsReady ? '提交上架审核' : '发布到集市'}
          </Action>
        </View>
      )}
    </Page>
  )
}
