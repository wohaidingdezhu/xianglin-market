import bike from '../src/assets/bike.png'
import chair from '../src/assets/chair.png'
import camera from '../src/assets/camera.png'
import lamp from '../src/assets/lamp.png'
import pot from '../src/assets/pot.png'

const paths = {
  clock: 'M12 7v5l3 2 M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0Z',
  check: 'm5 12 4.5 4.5L19 7',
  close: 'M6 6l12 12M6 18 18 6',
  code: 'm7 7-5 5 5 5m10-10 5 5-5 5m-4-13-3 16',
  back: 'm15 6-6 6 6 6',
  next: 'm9 6 6 6-6 6',
  reset: 'M3 4v6h6M3 10a9 9 0 1 1 1.5 7',
  arrow: 'M3 12h17m-6-6 6 6-6 6',
  copy: 'M9 8h11v13H9zM5 16H3V3h11v2',
  bulb: 'M9 17c0-4-4-4-4-9a7 7 0 0 1 14 0c0 5-4 5-4 9zM10 21h4',
  quiz: 'm14 5 5 5M4 20l5-1L21 7l-5-5L4 14Z',
  screen: 'M3 4h18v14H3zM10 8l5 3-5 3zM9 21h6',
  lock: 'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3',
  save: 'M6 4h12v17l-6-4-6 4Z',
}
export function Icon({ name, size = 18 }: { name: keyof typeof paths; size?: number }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.85"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  )
}

export function Logo() {
  return (
    <svg width="37" height="37" viewBox="0 0 40 40" aria-hidden="true">
      <rect width="40" height="40" rx="12" fill="#365fce" />
      <path d="M7 16q7-1 12 3v13q-5-4-12-3zm26 0q-7-1-12 3v13q5-4 12-3z" fill="white" />
      <path d="M19 16q-7-1-7-7 7 0 7 7" fill="#ffd07c" />
      <path d="M20 16Q20 7 29 6q0 8-9 10" fill="#a3e9d0" />
    </svg>
  )
}

// 用项目插画表达同一个商品在两种排序下的位置，编号贯穿整节练习。
const goods: Record<string, [string, string, string, string]> = {
  D1: [pot, '陶瓷花盆', '示例', '10:00'],
  C1: [lamp, '小台灯', '溪口镇', '09:50'],
  A2: [chair, '实木椅', '青山镇', '09:30'],
  B1: [camera, '照相机', '青山镇', '09:20'],
  A1: [bike, '自行车', '青山镇', '09:40'],
}

export function Goods({ values, choice }: { values: string[]; choice: number }) {
  return (
    <ol className="goods">
      {values.map((id) => {
        const [src, title, origin, time] = goods[id]
        const town = id === 'B1' && choice === 1 ? '溪口镇' : origin
        return (
          <li key={id} className={'good ' + id}>
            <div className="picture">
              <img src={src} alt="" />
              <b>{id}</b>
            </div>
            <strong>{title}</strong>
            <small>
              {town}
              <span>·</span>
              {time}
            </small>
          </li>
        )
      })}
    </ol>
  )
}

const labels: Record<string, string> = {
  pending_review: '待审核',
  available: '在售',
  reserved: '已预订',
  sold: '已售',
  pending: '待付款',
  paid: '已支付',
  cancelled: '已取消',
  completed: '已完成',
  refund_requested: '等待卖家同意',
  refunding: '退款中',
  refund_issue: '退款异常',
  refunded: '已退款',
}
export function Values({
  fields,
  values,
  other,
}: {
  fields: string[]
  values: string[]
  other: string[]
}) {
  return (
    <dl className="stats">
      {fields.map((name, i) => {
        const v = values[i],
          differs = v !== other[i]
        return (
          <div key={name} className={differs ? 'different' : ''}>
            <dt>{name}</dt>
            <dd>{labels[v] || v}</dd>
            {labels[v] && <code>{v}</code>}
            {differs && (
              <small>
                另一组为 <span>{labels[other[i]] || other[i]}</span>
              </small>
            )}
          </div>
        )
      })}
    </dl>
  )
}

export function Hills() {
  return (
    <svg className="hills" viewBox="0 0 270 132" fill="none" aria-hidden="true">
      <circle cx="212" cy="43" r="23" fill="#ffda91" />
      <path d="M0 83Q60 26 114 64T217 66Q240 46 270 50V132H0" fill="#e1eafa" />
      <path d="M0 75Q39 66 94 84Q157 95 211 70T270 64V132H0" fill="#bdcff1" />
      <path d="M0 94Q135 70 270 102V132H0" fill="#88a6dc" />
      <path d="m92 66 19-15 20 15v21H92" fill="#fffdf4" />
      <path d="M109 52h35l19 15h-34z" fill="#4f71ae" />
      <path d="M129 67h31v19h-31z" fill="#ebf1fc" />
      <path d="m90 67 20-16 19 16" strokeWidth="4" stroke="#3e619b" />
      <path d="M105 88V74h10v14m23-9v-6h6v6m5 0v-6h6v6" fill="#6686bd" />
      <g fill="#4169a5">
        <path d="M57 87Q62 15 70 87m4 0Q83 37 86 87m89 1q8-79 15 0m4 2q7-56 15 0" />
      </g>
      <path d="M0 100Q141 78 270 95V132H0Z" fill="#dce9ff" />
      <path
        d="M270 103Q161 72 0 120v12h270M12 101Q133 69 253 124"
        stroke="#9fbbe9"
        strokeWidth="3"
      />
      <path d="M0 86Q116 86 190 132H0" fill="#567fbd" />
      <path d="M0 96q73-2 153 36M0 109q49 0 100 23" stroke="#f5f7fd" strokeWidth="2" />
      <path d="M270 81q-70 5-166 51h166Z" fill="#9cbdb9" />
      <path
        d="M270 93q-62 6-128 39m128-25q-43 6-86 25m86-12-42 12"
        stroke="#f8fbff"
        strokeWidth="2"
      />
      <path
        d="M56 29q5 0 8 4 2-5 7-5m5-8q5 0 7 3 2-4 6-4"
        stroke="#6381b5"
        strokeWidth="1.5"
        strokeLinecap="round"
      />
    </svg>
  )
}
