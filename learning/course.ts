// 教学文案与运行结果分开维护。每步用一段稳定的源码定位关键行，构建时再查行号。
type Source = [file: string, anchor: string]
type Step = [
  stage: string,
  source: Source,
  explanation: string | [string, string],
  alternativeSource?: Source,
]
export interface Quiz {
  prompt: string
  choices: string[]
  correct: number
  why: string
  review: [step: string, choice: 0 | 1]
}
export interface Lesson {
  name: string
  test: string
  title: string
  intro: string
  minutes: number
  setting: string
  choices: [string, string]
  fields: string[]
  steps: Step[]
  quiz: Quiz[]
}

export const lessons: Lesson[] = [
  {
    name: '首页推荐',
    test: 'TestLearnRanking',
    minutes: 5,
    title: '为什么同一位卖家的商品会被隔开？',
    intro: '你在青山镇逛集市。跟着这 5 件闲置，看看 Go 和 Java 怎样决定展示顺序。',
    setting: 'B1 所在乡镇',
    choices: ['青山镇', '溪口镇'],
    fields: [],
    steps: [
      [
        '原始输入',
        ['src/pages/home/useMarketFeed.js', 'const near ='],
        'A1 和 A2 来自同一位卖家。时间越晚，发布越新。试着猜一猜，示例商品 D1 会排在第几位？',
      ],
      [
        'Go 本地排序',
        ['ranker.go', 'if local :='],
        [
          'Go 先排用户实发，再优先同镇，最后看发布时间。C1 虽然更新，却排在 B1 后面。Java 忙时，首页就用这个顺序。',
          'B1 搬到溪口镇，和 C1 都是外镇商品。C1 发布更晚，所以排在 B1 前面。示例商品 D1 始终排在实发之后。',
        ],
      ],
      [
        'Java 同组穿插',
        ['FeedRanker.java', 'Collections.rotate('],
        [
          'Java 从原始输入重新排序，再向后找最多 6 件。A1 后面又是卖家 A，于是把同镇的 B1 挪到第二位，A2 顺延。',
          '同镇只有 A1、A2。Java 不会为隔开卖家而把外镇商品提前，所以结果和 Go 一致。切回青山镇对比第二位。',
        ],
      ],
    ],
    quiz: [
      {
        review: ['Java 同组穿插', 0],
        prompt: 'B1 在青山镇时，Java 会把哪件商品排到第二位？',
        choices: ['A2 实木椅', 'B1 照相机', 'C1 小台灯'],
        correct: 1,
        why: 'A1 保留首位。B1 与 A2 同镇，卖家不同，可以插到 A1 和 A2 之间。',
      },
      {
        review: ['Java 同组穿插', 1],
        prompt: '如果 B1 改到溪口镇，Java 为什么让 A1 和 A2 相邻？',
        choices: ['外镇商品被删除了', '价格更低', '同镇商品仍然优先'],
        correct: 2,
        why: 'near 影响排序，village 才用于过滤。外镇的 C1、B1 仍在结果里，不能越过同镇优先组。',
      },
    ],
  },
  {
    name: '下单与支付',
    test: 'TestLearnOrderJourney',
    minutes: 7,
    title: '木桌什么时候从首页消失？',
    intro: '一张木桌标价 220 元。跟着买家点两次下单，再看看金额少一分钱会怎样。',
    setting: '通知中的金额',
    choices: ['220.00 元', '219.99 元'],
    fields: ['商品库存', '订单状态', '首页商品'],
    steps: [
      [
        '卖家送审',
        ['feed.go', 'r["status"] != "pending_review"'],
        '卖家仍能在自己的发布里看到木桌。公开商品索引会排除待审核记录，所以首页暂时没有它。',
      ],
      [
        '运营通过',
        ['ops.go', 'v["status"] = "available"'],
        '运营通过审核时还会检查卖家是否开通收款。商品变成在售，首页开始展示。',
      ],
      [
        '重复下单',
        ['orders.go', 'if o := a.index.pending[id]'],
        '第一次下单就锁定这件闲置。第二次返回同一笔待付单。请求里故意填了 1 分，服务端仍按商品记录收取 22000 分。',
      ],
      [
        '拿到预支付参数',
        ['payments.go', 'pkg := "prepay_id="'],
        '收银台参数只用于发起支付。此时库存已经被预订，订单还没收到成功通知。',
      ],
      [
        '首次通知',
        ['payments.go', 'matchesCents(amount["total_amount"]'],
        [
          '模拟通知通过验签、订单、付款人和金额核对。订单改为已支付，库存同时改为已售。',
          '21999 分与订单的 22000 分不相等。即使模拟通知签名有效，服务端也会返回 400，保留待付款订单。',
        ],
      ],
      [
        '重复通知',
        ['payments.go', 'if o["transactionId"] == tx'],
        [
          '相同交易号的通知再次到达，通过核对后直接返回。重复请求不会重复记账，这叫幂等。',
          '第二次通知金额仍然不符，依旧在交易号判断之前被拒绝。',
        ],
        ['payments.go', 'matchesCents(amount["total_amount"]'],
      ],
    ],
    quiz: [
      {
        review: ['重复下单', 0],
        prompt: '同一买家连续点两次下单，付款前有几笔待付款订单？',
        choices: ['0 笔', '1 笔', '2 笔'],
        correct: 1,
        why: '待付款索引按商品编号查找。发现已有同一买家的待付款单时，直接返回原单。',
      },
      {
        review: ['首次通知', 1],
        prompt: '订单为 220 元，签名有效的通知写了 219.99 元，会发生什么？',
        choices: ['拒绝通知，保留预订', '确认已支付', '自动释放库存'],
        correct: 0,
        why: '金额必须按分精确一致。拒绝错误通知不等于关单，也不会释放库存。',
      },
    ],
  },
  {
    name: '关单与并发',
    test: 'TestLearnCloseRace',
    minutes: 6,
    title: '付款通知和关单请求，谁先到？',
    intro: '让模拟微信暂停返回关单结果，再决定是否先送达付款通知。比较关单返回后的库存。',
    setting: '等待关单时',
    choices: ['收到付款通知', '没有付款通知'],
    fields: ['订单状态', '商品库存', '操作标记'],
    steps: [
      [
        '等待付款',
        ['orders.go', 'p["status"] = "reserved"'],
        '买家预订了木桌，已经尝试支付，尚未确认付款。买家现在想取消订单。',
      ],
      [
        '发出关单请求',
        ['operations.go', 'a.mu.Unlock()'],
        '查单显示未付，Go 向微信请求关单。等待时放开业务锁，保留这笔订单的操作标记。此时再点取消会收到 409，其他订单仍可处理。',
      ],
      [
        '等待关单响应',
        ['payments.go', 'a.setInventory(o, "paid"'],
        [
          '付款成功通知先到。通知有独立的验证入口，可以在关单响应返回前把状态改为已支付、已售。',
          '这段时间没有收到付款通知。关单还没有确认，系统也不能提前把商品放回首页。',
        ],
        ['operations.go', 'a.active[key] = true'],
      ],
      [
        '关单返回',
        ['payments.go', 'a.setInventory(o, "cancelled"'],
        [
          '旧关单请求拿回锁后发现订单已支付，跳过释放库存。去源码里看最后一个 pending 条件。',
          '响应成功，复核订单仍然待付，系统才同时取消订单、恢复在售，并清除操作标记。',
        ],
      ],
    ],
    quiz: [
      {
        review: ['发出关单请求', 0],
        prompt: '等待微信时放开业务锁，同一笔订单靠什么防止重复操作？',
        choices: ['整个网站暂停', '只靠禁用按钮', '按订单号保留操作标记'],
        correct: 2,
        why: 'begin 记录正在处理的订单号，defer 在函数退出时清理。其他订单仍可以继续。',
      },
      {
        review: ['关单返回', 0],
        prompt: '付款已经确认，先前的关单请求这时返回，木桌该怎么处理？',
        choices: ['继续保持已售', '恢复在售', '重新创建订单'],
        correct: 0,
        why: '关单返回后必须复核当前状态。已经是 paid 的订单不能被过时响应改回 cancelled。',
      },
    ],
  },
  {
    name: '事务与回滚',
    test: 'TestLearnRollback',
    minutes: 6,
    title: '订单写进去了，库存写失败了呢？',
    intro: '在临时 SQLite 数据库里故意让库存更新失败，再重新打开数据库，看哪些记录被保留。',
    setting: '首次库存写入',
    choices: ['触发错误', '正常写入'],
    fields: ['数据库订单', '商品库存', '提交版本'],
    steps: [
      [
        '写入之前',
        ['orders.go', 'a.commit(writeSet{orders: Rows{o}, products: Rows{p}})\n\treturn o'],
        '木桌在售。订单与库存要放到同一笔数据库事务里，要么一起成功，要么一起撤销。',
      ],
      [
        '首次写入',
        ['sqlite.go', 'writeRows(tx, "products"'],
        [
          '订单写入后，测试触发器让库存更新失败。这时函数提前返回，延迟执行的 Rollback 撤销了订单和版本号变化。',
          '订单和库存都写入成功，事务一次提交。数据库版本只增加 1。',
        ],
      ],
      [
        '重新打开数据库',
        ['store.go', 'a.db = clean'],
        [
          '服务先恢复内存索引，测试又单独打开数据库核对。订单数还是 0，说明磁盘上也没有半笔订单。',
          '重新打开数据库仍能看到待付单和预订库存。加载时根据已保存的订单重新建立索引。',
        ],
        ['index.go', 'a.index.track(o)'],
      ],
      [
        '再次下单',
        ['orders.go', 'if o := a.index.pending[id]'],
        [
          '移除故障后再下单，终于保存了 1 笔订单。第一次失败没有占住库存或消耗版本号。',
          '第二次下单直接复用原来的待付单，数据库版本仍然不变。',
        ],
      ],
    ],
    quiz: [
      {
        review: ['首次写入', 0],
        prompt: '库存更新失败时，先写入的订单会怎样？',
        choices: ['保留一条异常订单', '随事务一起回滚', '留到下次启动再删'],
        correct: 1,
        why: '两次写入共用同一个 tx。提交前任何一步出错，事务都会回滚。',
      },
      {
        review: ['重新打开数据库', 0],
        prompt: '为什么测试还要重新打开一次数据库？',
        choices: ['防止修改原代码', '重新登录买家', '核实磁盘记录与内存一致'],
        correct: 2,
        why: '只看内存不能证明持久化正确。重新打开数据库还能检验启动时能否重建正确的库存和订单索引。',
      },
    ],
  },
  {
    name: '分账与退款',
    test: 'TestLearnRefund',
    minutes: 7,
    title: '卖家同意后，为什么还没退款？',
    intro: '从一笔已分账的 220 元订单开始。示例服务费为 2.20 元，观察回退结果怎样影响全额退款。',
    setting: '服务费回退',
    choices: ['回退成功', '回退失败'],
    fields: ['订单状态', '服务费', '退款申请次数'],
    steps: [
      [
        '交易完成',
        ['orders.go', 'o["fee"] = min('],
        '本课从模拟的已完成订单开始。测试费率为 1%，按分计算，22000 分对应 220 分服务费。',
      ],
      [
        '买家申请',
        ['orders.go', 'a.set(o, "refund_requested")'],
        '买家提出退款，系统保存申请前的订单状态，等待卖家处理。目前还没有向微信发起退款。',
      ],
      [
        '卖家同意',
        ['refunds.go', 'if d["result"] == "FAILED"'],
        [
          '先退回已分出的服务费，再查询原退款单。没有重复记录时才申请全额退款，目前仍在等待结果。',
          '模拟回退失败，订单标记为退款异常，提交退款的次数仍为 0。请留意这里的提前返回。',
        ],
      ],
      [
        '核对结果',
        ['refunds.go', 'a.set(o, "refunded")'],
        [
          '模拟成功通知通过核对后才显示已退款。木桌可能已经交付，系统不会自动将它重新上架。',
          '手动刷新只查询原退款单。查无结果时保留异常状态，交给运营核实，不会再次退服务费或申请退款。',
        ],
        ['reconcile.go', 'ensure(a.queryRefund(o)'],
      ],
    ],
    quiz: [
      {
        review: ['卖家同意', 0],
        prompt: '这笔已分账的订单，卖家同意全额退款后先处理哪一项？',
        choices: ['服务费回退', '把木桌重新上架', '直接标为已退款'],
        correct: 0,
        why: '已经分出的服务费需要先回退，随后才能在查询原退款单后决定是否提交全额退款。',
      },
      {
        review: ['核对结果', 1],
        prompt: '回退失败后手动刷新，查不到退款单时应该怎样处理？',
        choices: ['再发一次退款', '保留异常，交运营核实', '自动改成已退款'],
        correct: 1,
        why: '查无结果不能证明所有前置步骤都成功，刷新操作只查询原单，避免重复资金操作。',
      },
    ],
  },
]
