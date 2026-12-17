# 乡邻集

乡村二手交易微信小程序。打开首页就能看到在售物品的照片、价格和所在村，浏览与搜索无需登录。平台提供买卖双方联系、线上支付货款和线下自提功能。

## 本地运行

构建工具需要 Node.js 20.19+ 与 npm，服务端构建需要 Go 1.22+、JDK 17+、C 编译器及启用 CGO 的 Go 环境。SQLite 驱动随 Go 服务编译，运行时无需安装 sqlite3 命令行。请从项目根目录运行。

```sh
npm ci
npm run build
npm start
```

打开 <http://127.0.0.1:3210>。体验版含明确标注的虚构示例；自己发布的商品可进入首屏。模拟支付不会扣款。初次启动会编译 Java 排序程序与 Go 服务。已有前端构建时，服务本身可直接执行 `.build/market`。开发者工具导入项目根目录，根配置指向 `dist/weapp/`。

## 从源码学一笔交易

- 运行 `npm run learn`，查看同一批商品在 Go 与 Java 中的排序，以及木桌从审核到模拟到账的状态变化。按[三节源码练习](docs/learning.md)逐步对照输出。
- 运行 `npm run preview:ops`，打开 [运营工作台演示](http://127.0.0.1:3212/ops/)。演示只监听本机，数据保存在内存，独立于 3210 的集市。可重置演示记录，卖家同步和退款查询均为模拟。
- 正式工作台需要[独立配置](docs/launch.md#运营工作台)，网页不能提交进件资料、发起退款或执行分账。

## 目录与运行边界

| 模块 | 职责 |
| --- | --- |
| `src/pages/`、`src/ui.jsx` | Taro + React 实现七个页面，微信和 H5 共享组件与业务交互。 |
| `src/pages/home/useMarketFeed.js`、`src/usePageReturn.js` | 管理首页加载、筛选、游标、页面返回和过期刷新。页面组件只负责界面与交互。 |
| `src/api.js` | 会话、网络、图片上传及微信收银台等端能力。H5 使用同源 API，微信包通过构建变量 `MARKET_API` 指向 HTTPS 后端。 |
| `admin/` | 独立 React + TypeScript 工作台。列表读取由 `useQueue.ts` 管理，确认与提交由 `useDecision.ts` 管理，编译到 `dist/ops`。 |
| `backend/api/main.go`、`http.go`、`listings.go` | Go 服务启动、路由与鉴权分流、发布与举报。用户端、工作台及 CLI 共用一个业务进程。 |
| `backend/api/ops_auth.go`、`ops.go`、`dashboard.go` | 运营授权、审核与处理、列表字段筛选和分页。`sellers.go` 处理卖家入驻。 |
| `backend/api/orders.go`、`payments.go`、`settlement.go`、`refunds.go` | 订单与库存、微信付款、交付结算和退款各自独立。`reconcile.go` 按状态同步，签名和验签在 `wechat.go`。 |
| `backend/feed/FeedRanker.java` | Java 推荐排序。Go 按需启动一个常驻子进程，通过本机管道传入候选位置、匿名卖家分组、乡镇匹配标记、价格和时间。返回排序位置，不接触会话或支付数据。 |
| `backend/api/feed.go`、`ranker.go` | 商品筛选、分页和剩余库存复核。公开浏览读取已提交的只读商品快照。Go 负责最新、低价排序和推荐不可用时的基础排序。 |
| `backend/api/accounts.go`、`messages.go` | 登录、资料和收藏查询，以及会话摘要与消息分页。 |
| `backend/api/operations.go` | 按订单和卖家隔离操作。等待微信响应时允许其他请求继续处理，回调可及时更新订单。 |
| `backend/api/index.go` | 按商品、订单号、待付款商品和参与人建立索引。只读商品副本在库存提交后按件替换。 |
| `backend/api/store.go`、`sqlite.go`、`schema.sql` | 管理单次提交涉及的数据、旧库迁移和事务回滚。体验模式继续使用本地 JSON。 |
| `backend/api/sqlite_messages.go` | 按发送方、接收方和商品查询最近消息，历史记录按需读取。 |

首页每页最多展示 12 件。推荐档按用户实发优先、资料乡镇优先和上架时间排序，在同一优先组内穿插不同卖家的商品。访客可以主动选择乡镇，也可切换最新或低价。登录后可直接在首页卡片收藏、取消收藏，同一筛选条件刷新时会保留现有卡片直至数据返回。正式库只展示审核通过且可交易的物品。翻页沿用当次排序，并复核库存；下拉刷新会获取新上架的商品。

## 运行与升级

- Java 正在处理其他推荐、管道超时或排序失败时，Go 仍按实发、同乡和时间排序。此时暂时省略卖家穿插。单次管道读写限时 1 秒，进程故障后等 10 秒再尝试启动。
- 首页首次展示只取一次商品流。返回时携带上次的 `ifVersion`，目录、库存和筛选条件均未变时保留已加载的各页。变更、手动刷新和超过 9 分钟后返回会重新取首屏。
- 首页与详情共用 `src/useFavorites.js`，重复提交相同收藏状态不会反向切换。个人页通过 `GET /api/me?include=saved` 直接获取本人的收藏和发布。登录检查与发布页用 `?view=basic` 获取基本资料。
- 消息列表调用 `GET /api/messages?view=threads`，每个会话只返回最新一条。打开会话后用 `?view=chat&productId=…&peerId=…` 每次取 30 条。需要更早记录时传回响应中的 `before`。
- 微信模式按订单互斥，预支付、关单、退款与后台同步不会对同一订单同时发起。支付和退款通知单独验签入账，较晚返回的查询不能覆盖已确认的结果。卖家收款状态同步为受限后，相关物品暂停公开展示，原订单和咨询记录保留。

体验库 `.data/store.json` 格式不变。微信模式的 SQLite 旧库在首次写入时迁移为 `rows-v3`。订单、商品和消息逐条保存，预订、支付入账和关单时，订单与库存同一事务提交。**升级前停服备份数据库和上传目录，旧程序无法直接读取升级后的库。** 详见[升级与回退说明](docs/launch.md#数据库升级与回退)。

当前面向单实例试点。Go 复用一个 SQLite 连接，写入仍串行提交。商品、订单和用户在启动时加载，用户、登录会话、收藏、举报和上传信息仍按集合保存。多实例部署前需要将库存条件更新和订单状态校验移入共享数据库，处理各实例的索引更新，并用真实业务量验证容量。

## 验证与上线

`npm run check` 使用 TypeScript 检查小程序、H5 和独立工作台源码，再运行 `go vet`。测试使用临时库与微信接口替身。

```sh
npm run check
npm test
go test -race ./backend/...
```

- [测试范围与验收记录](docs/verification.md)
- [微信后台开通及真实交易配置](docs/launch.md)
- [产品设计与开源参考](docs/product.md)
- [无广告盈利建议](docs/business.md)
