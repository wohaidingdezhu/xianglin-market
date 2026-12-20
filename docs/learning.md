# 乡邻集源码课堂

按 [开发环境](../README.md#本地运行) 准备好 Node、Go、JDK 和 C 编译器。首次使用先在项目根目录运行 `npm ci`，然后执行下面的命令。

```sh
npm run learn:lab
```

打开 [源码课堂](http://127.0.0.1:3214/)。服务仅监听本机，按 Ctrl+C 停止。课堂独立运行，无需启动小程序、交易服务或运营工作台。

**第一次只花 5 分钟**，打开第一课，先猜猜最新发布的 D1 会排第几。点两次「下一步」，切换 B1 所在乡镇，观察第二位。点「查看源码」找到做决定的代码，再答两道题。答错时点「回看」会自动选中题目对应的条件和步骤。答对两题算完成一课。

| 课次 | 只改一个条件 | 试着说清楚 |
| --- | --- | --- |
| 1 · 首页推荐 | B1 在本镇或外镇 | 什么时候同一卖家的商品仍然相邻 |
| 2 · 下单与支付 | 付款通知少一分钱 | 预订、付款、已售分别发生在什么时候 |
| 3 · 关单与并发 | 关单时有没有收到付款通知 | 哪一步能防止已售商品再次上架 |
| 4 · 事务与回滚 | 第一次更新库存时触发错误 | 怎么证明磁盘上没有留下半笔订单 |
| 5 · 分账与退款 | 已分出的服务费回退失败 | 哪个条件挡住了退款申请 |

**只看终端**时运行 `npm run learn`。5 行 `--- PASS` 和最后的 `PASS` 表示五课通过。日志中的 `lesson rollback` 和 `FAILED` 是刻意模拟的故障。每节也可以复制源码弹窗或下文中的命令单独运行。`-run` 选择测试，`-count=1` 强制重跑，`-v` 打印每一步。

**保存与复习**。进度和错题只保存在当前浏览器。打开错题本，先独立重答，答对自动移除。已答对的题可以点「再答一次」。浏览器禁用本地存储时仍可练习，刷新后进度会丢失。

**运行范围**。课堂在构建时调用本机 Go、Java 和临时 SQLite 数据库，支付与退款使用临时密钥及模拟微信接口。浏览器只回放已生成的两组结果，切换条件不会请求微信或修改集市数据。源码片段用于对照业务流程，第一课演示排序时会直接调用 Go 和 Java，无需先打开首页。

## 1. 为什么同一位卖家的两件商品没有挨在一起

打开 [TestLearnRanking](../backend/api/learn_test.go)，把 A1、A2 理解成同一位卖家的两件闲置。A 和浏览者在青山镇，C 在溪口镇，D 是同镇示例。B1 的位置可以切换。发布时间读 `createdAt`，课堂把相对时间换算成 09:20 到 10:00 的示例时刻。

| 运行阶段 | 预期顺序 | 原因 |
| --- | --- | --- |
| 输入 | D1 C1 A2 B1 A1 | 故意打乱，避免误以为输入已经排好 |
| B1 同镇，Go 本地排序 | A1 A2 B1 C1 D1 | 用户实发优先，同组内同镇优先，然后按时间从新到旧 |
| B1 同镇，Java 推荐 | A1 B1 A2 C1 D1 | 保留第一件，在相同优先组中让不同卖家交替出现 |
| B1 外镇，Go 与 Java 推荐 | A1 A2 C1 B1 D1 | 不把外镇商品提到同镇商品前面 |

**跟一次请求**

1. [useMarketFeed.js](../src/pages/home/useMarketFeed.js) 把用户所在乡镇作为 `near` 传入。选择筛选乡镇时还会传 `village`。前者影响优先级，后者过滤商品。
2. [feed.go](../backend/api/feed.go) 的 `products` 过滤库存、分类和搜索词。最新、低价在 Go 排序，推荐交给 [ranker.go](../backend/api/ranker.go) 的 `recommend`。
3. Go 用本机管道写入匿名卖家编号、示例标记、同镇标记、时间和价格。[FeedRanker.java](../backend/feed/FeedRanker.java) 读取相同顺序的字段，返回下标。Java 进程忙或出错时，Go 采用本地排序。
4. Go 检查返回下标是否重复或越界，再按最新库存取出最多 12 件。游标 `cursor` 记录剩余商品顺序，`ifVersion` 用来判断返回首页时能否保留之前的多页列表。

**动手试一试**。在「Java 同组穿插」切换两次乡镇。到 `alternateSellers` 里找出哪一个 `break` 阻止了跨组穿插。Go 和 Java 分别对原始输入排序，所以 Go 调用 `localRank` 前要用 `slices.Clone` 复制切片，保留 Java 的输入。

```sh
go test ./backend/api -run '^TestLearnRanking$' -count=1 -v
```

## 2. 木桌什么时候应该从首页消失

```sh
go test ./backend/api -run '^TestLearnOrderJourney$' -count=1 -v
```

例子只放了一张 220 元的木桌。分别看商品状态与订单状态，两者回答的问题不同。商品状态决定还能不能卖，订单状态记录这笔交易进展到了哪一步。

| 动作 | 商品 | 首页件数 | 订单 |
| --- | --- | ---: | --- |
| 送审 | pending_review | 0 | 无 |
| 通过上架 | available | 1 | 无 |
| 同一买家点击两次下单 | reserved | 0 | 一笔 pending |
| 取得模拟预支付参数 | reserved | 0 | pending |
| 首次和重复收到 220.00 元成功通知 | sold | 0 | paid |
| 换一组测试，两次都收到 219.99 元的通知 | reserved | 0 | pending |

在「首次通知」切换金额。少一分钱时 HTTP 返回 400，库存仍为买家保留。两个分支的首页都看不到木桌。只看首页无法判断是否付款成功。

```mermaid
sequenceDiagram
    participant U as React 小程序
    participant G as Go 交易服务
    participant D as SQLite
    participant W as 微信接口
    U->>G: POST /api/orders
    G->>D: 同一事务保存待付订单和预订库存
    G-->>U: 订单号和金额
    U->>G: POST /api/payments/prepay
    G->>W: 使用订单快照请求预支付
    W-->>G: 预支付单号
    G-->>U: 调起收银台的参数
    W->>G: 支付结果通知
    G->>G: 验签、解密、核对订单与金额
    G->>D: 同一事务保存已付订单和已售库存
    U->>G: 重新读取订单状态
```

图示为微信模式的一条成功路径。学习测试使用内存记录及模拟微信响应，单独的 SQLite 测试覆盖落盘和回滚。真实请求中，主动查单和通知都可能先到。

- 在 [orders.go](../backend/api/orders.go) 搜 `createOrder`。请求故意传入 1 分，服务端从木桌记录取出 22000 分。同一买家再点一次，按商品编号找到待付订单并返回原单，这就是这个接口的幂等行为。
- 在 [payments.go](../backend/api/payments.go) 搜 `paid`。相同交易号重复到达时直接返回。核对金额需要整分，不能把 22000.9 截断成 22000。

## 3. 付款通知和关单请求，谁先到

```sh
go test ./backend/api -run '^TestLearnCloseRace$' -count=1 -v
```

打开 [TestLearnCloseRace](../backend/api/learn_transaction_test.go)，先看 `wait()` 和 `resume()` 之间发生了什么。[pauseUpstream](../backend/api/operations_test.go) 用 Go 通道暂停模拟微信响应，不靠等待固定秒数猜测请求顺序。

1. 买家取消，查单仍为未付。请求关单期间，[operations.go](../backend/api/operations.go) 的 `outsideStore` 释放业务锁，`begin` 保留订单操作标记。同一笔订单再次取消会收到 409。
2. 切换「收到付款通知」。独立处理的付款通知可以先把订单改成 `paid`，库存改成 `sold`。关单返回也不能把木桌放回首页。
3. 切换「没有付款通知」。等关单成功并复核订单仍为 `pending`，才会变成 `cancelled` 和 `available`。两个分支最后都释放操作标记。

**找一行代码**。在 [payments.go](../backend/api/payments.go) 的 `closeOrder` 里找到最后一次判断 `pending` 的位置。试着解释为什么只在发请求前检查一次还不够。

## 4. 订单写入后，库存更新失败了怎么办

```sh
go test ./backend/api -run '^TestLearnRollback$' -count=1 -v
```

[TestLearnRollback](../backend/api/learn_transaction_test.go) 在临时库里安装一个触发器，让更新库存的 SQL 失败。点击「重新打开数据库」，对比两组结果。

| 观察点 | 首次触发错误 | 正常写入 |
| --- | --- | --- |
| 开始 | 0 笔，在售，v1 | 0 笔，在售，v1 |
| 第一次下单 | 503，0 笔，在售，v1 | 201，1 笔，已预订，v2 |
| 从磁盘重新读取 | 0 笔，在售，v1 | 1 笔，已预订，v2 |
| 去掉故障，同一买家再次下单 | 成功新建 1 笔，v2 | 复用之前的订单，仍为 1 笔，v2 |

按顺序看 [orders.go](../backend/api/orders.go) 的 `createOrder`、[store.go](../backend/api/store.go) 的 `commit`、[sqlite.go](../backend/api/sqlite.go) 的 `writeRows`。两次写入共用一个事务 `tx`。失败时订单、库存和提交版本一起回滚。内存数据也会被替换，[index.go](../backend/api/index.go) 根据恢复后的记录重建索引。

**找两个证据**。在测试中分别找到读取内存的 `observe` 和重新打开磁盘库的 `reopen`。只看浏览器提示「下单失败」，能证明数据库里没有那笔订单吗？

## 5. 卖家同意后，为什么还没退款

```sh
go test ./backend/api -run '^TestLearnRefund$' -count=1 -v
```

[TestLearnRefund](../backend/api/learn_transaction_test.go) 直接准备一笔已完成、已分账的订单。示例金额 22000 分，按测试费率 1% 计算，服务费是 220 分。想追溯这笔钱何时分出，可先读 [settlement.go](../backend/api/settlement.go)。

- 回退成功时，[refunds.go](../backend/api/refunds.go) 先查询原退款单。查无记录才提交一次全额退款，状态为 `refunding`。收到并核对模拟成功通知后才变为 `refunded`，商品仍为已售。
- 回退失败时，`refund` 提前返回，状态为 `refund_issue`。再手动刷新，[reconcile.go](../backend/api/reconcile.go) 只按原退款单号查询。模拟查询返回无记录，异常保留，应由运营核实，退款申请次数仍为 0。

**区分两次操作**。在「卖家同意」切换回退结果，观察服务费和退款申请次数。尝试说出 220 分与 22000 分分别对应哪一次请求。

## 加练 · 运营点下架时，买家刚好下了单怎么办

```sh
npm run preview:ops
```

打开 [本地运营工作台](http://127.0.0.1:3212/ops/)。运行期间所有浏览器共享这份演示数据，「重置演示」可恢复初始状态。它和 3210 的集市使用独立数据。

1. 在「商品审核」选中洗衣机，观察「通过上架」不可用。到「卖家入驻」选王师傅，模拟同步进度，再回来检查按钮。
2. 在「举报处理」选台灯，点击「下架商品」。填写具体原因前无法确认。处理后在「已处理」中核对记录。
3. 打开「交易跟进」中的退款异常单，查询原退款单。模拟成功后在「其他订单」中查看结果。网页没有发起退款的操作。

**对应源码**。列表查询在 [useQueue.ts](../admin/useQueue.ts)，操作确认在 [useDecision.ts](../admin/useDecision.ts)。前者取消过时的查询，后者保存点击时的商品或举报编号。Go 的 [dashboard.go](../backend/api/dashboard.go) 只给出获取列表当时的状态。[ops.go](../backend/api/ops.go) 在提交时再次调用 `canRemove`，避免下架已被预订的商品。

下面这条命令模拟真实的先后顺序。买家在运营读取举报后预订商品，下架请求应返回 HTTP 409，库存维持预订，举报仍可处理。第二个用例验证原退款单暂时查不到时不会重新发起退款。第三个用例同时提交通过和驳回，一次成功、一次返回 409。

```sh
go test ./backend/api -run '^(TestDeskCannotRemoveReservedItem|TestDeskRefundOnlyQueriesOriginalNumber|TestDeskCompetingReviews)$' -count=1 -v
```

## 怎样修改课堂

1. [learn_test.go](../backend/api/learn_test.go) 和 [learn_transaction_test.go](../backend/api/learn_transaction_test.go) 用 `record` 记录选定字段，用断言检查业务结果。先改测试，执行 `npm run learn`。
2. [course.ts](../learning/course.ts) 定义讲解、题目和源码定位。每题的 `review` 指向步骤名和条件下标，0 是左侧选项，1 是右侧选项。
3. [构建脚本](../scripts/build-learn.cjs) 运行测试，检查步骤和题目定位，再按唯一的源码片段计算行号。改完代码运行 `npm run build:learn`，刷新已打开的课堂即可。重新启动 `npm run learn:lab` 也会重新构建。
4. [study.ts](../learning/study.ts) 负责浏览器进度和错题，[lesson.tsx](../learning/lesson.tsx) 负责回放和答题，[main.tsx](../learning/main.tsx) 负责目录和源码弹窗。[本地 Go 服务](../tools/learn/main.go) 只提供三个静态文件，不提供执行测试的接口。

## 回顾

- **推荐服务停了，首页还能打开吗？** 能，Go 仍按实发、同镇和时间排序，只省去卖家穿插。
- **为什么下单后不能继续在首页推荐？** 一件闲置只有一份库存，待付款期间已为买家保留。
- **为什么按钮已经禁用，服务端还要检查？** 界面是上次查询的结果，提交前其他用户可能已经改变了库存。
- **本地都通过就能收款吗？** 仍需完成[真实微信联调](launch.md)。测试只验证本地程序在给定响应下的行为。
