# 读懂乡邻集的三条业务流程

第一次读代码可以先跑两个例子。使用 [README 的开发环境](../README.md#本地运行)，在项目根目录执行下面的命令。

```sh
npm run learn
```

看到两行 `--- PASS` 和最后的 `PASS` 就通过了。[learn_test.go](../backend/api/learn_test.go) 会编译并启动本机 Java 排序程序，再用内存 HTTP 请求走一遍商品审核、预订和模拟支付。测试创建临时签名密钥，无需填写微信凭据，也不会读取你的交易库或产生扣款。

**只有 10 分钟时**，先做第一节。第二节看订单和库存如何配合，第三节用工作台处理一条举报。建议先猜结果，再看日志，最后定位决定结果的那一行代码。

## 1. 为什么同一位卖家的两件商品没有挨在一起

打开 [TestLearnRanking](../backend/api/learn_test.go)，把 A1、A2 理解成同一位卖家的两件闲置。A、B 在青山镇，C 在溪口镇，D 是同镇示例。编号后的数字用来区分商品，发布时间读 `createdAt`。

| 运行阶段 | 预期顺序 | 原因 |
| --- | --- | --- |
| 输入 | D1 C1 A2 B1 A1 | 故意打乱，避免误以为输入已经排好 |
| Go 本地排序 | A1 A2 B1 C1 D1 | 用户实发优先，同组内同镇优先，然后按时间从新到旧 |
| Java 推荐 | A1 B1 A2 C1 D1 | 保留第一件，在相同优先组中让不同卖家交替出现 |
| 去掉 B1、D1 后的 Java 推荐 | A1 A2 C1 | 不把外镇商品提到同镇商品前面 |

**跟一次请求**

1. [useMarketFeed.js](../src/pages/home/useMarketFeed.js) 把用户所在乡镇作为 `near` 传入。选择筛选乡镇时还会传 `village`。前者影响优先级，后者过滤商品。
2. [feed.go](../backend/api/feed.go) 的 `products` 过滤库存、分类和搜索词。最新、低价在 Go 排序，推荐交给 [ranker.go](../backend/api/ranker.go) 的 `recommend`。
3. Go 用本机管道写入匿名卖家编号、示例标记、同镇标记、时间和价格。[FeedRanker.java](../backend/feed/FeedRanker.java) 读取相同顺序的字段，返回下标。Java 进程忙或出错时，Go 采用本地排序。
4. Go 检查返回下标是否重复或越界，再按最新库存取出最多 12 件。游标 `cursor` 记录剩余商品顺序，`ifVersion` 用来判断返回首页时能否保留之前的多页列表。

**动手改一次**。在测试里把 B1 的村镇改为溪口镇。先运行下方命令看断言提示。此时两种排序的前两件应都是 A1、A2，接下来是外镇的 C1、B1，最后是 D1。改完把测试数据还原再跑一次。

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
| 首次、再次收到同一笔成功通知 | sold | 0 | paid |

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
- 在 [operations.go](../backend/api/operations.go) 搜 `outsideStore`。等待微信时允许其他请求拿锁。单笔操作标记仍保留，支付通知可以先更新订单。旧请求拿回锁后仍要复核状态。
- 在 [store.go](../backend/api/store.go) 搜 `commit`。先提交订单和库存，再更新内存索引。[index.go](../backend/api/index.go) 中的 `byID` 面向公开详情，`byOwner` 还包含发布者自己的待审与驳回记录。

**动手观察两个故障**。第一条测试暂停关单请求，先送达支付通知，预期库存保持已售。第二条测试让 SQLite 拒绝更新库存，预期订单和库存一起回滚。回滚日志是故意触发的，最后两项都应通过。

```sh
go test ./backend/api -run '^(TestPaymentNotificationDuringCloseKeepsSoldStock|TestSQLiteRollsBackOrderIfStockUpdateFails)$' -count=1 -v
```

继续跟交易后半段时，依次看 [settlement.go](../backend/api/settlement.go) 的交付和结算、[refunds.go](../backend/api/refunds.go) 的分账回退和原单查询、[reconcile.go](../backend/api/reconcile.go) 的定时同步。

## 3. 运营点下架时，买家刚好下了单怎么办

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

## 回顾

- **推荐服务停了，首页还能打开吗？** 能，Go 仍按实发、同镇和时间排序，只省去卖家穿插。
- **为什么下单后不能继续在首页推荐？** 一件闲置只有一份库存，待付款期间已为买家保留。
- **为什么按钮已经禁用，服务端还要检查？** 界面是上次查询的结果，提交前其他用户可能已经改变了库存。
- **本地都通过就能收款吗？** 仍需完成[真实微信联调](launch.md)。测试只验证本地程序在给定响应下的行为。
