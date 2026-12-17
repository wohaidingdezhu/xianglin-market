package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// npm run learn 直接调用项目中的 Go 排序和 Java 子进程。
// 练习时可以先猜结果，再改一件商品的乡镇或卖家，观察哪个断言会改变。
func TestLearnRanking(t *testing.T) {
	a := fixture(t, false)
	const near = "青山镇"
	// A1 和 A2 来自同一位卖家。C1 更新却来自外镇，D1 是同镇示例。
	input := Rows{
		{"id": "D1", "sellerId": "D", "createdAt": 60, "village": near, "sample": true},
		{"id": "C1", "sellerId": "C", "createdAt": 50, "village": "溪口镇"},
		{"id": "A2", "sellerId": "A", "createdAt": 30, "village": near},
		{"id": "B1", "sellerId": "B", "createdAt": 20, "village": near},
		{"id": "A1", "sellerId": "A", "createdAt": 40, "village": near},
	}
	check := func(name string, rows Rows, expected string) {
		t.Helper()
		ids := make([]string, 0, len(rows))
		for _, p := range rows {
			ids = append(ids, str(p["id"]))
		}
		got := strings.Join(ids, " ")
		t.Logf("%s → %s", name, got)
		if got != expected {
			t.Fatalf("预期顺序 %s", expected)
		}
	}

	// Go 的稳定排序直接移动切片里的元素，因此复制切片，给两种实现同样的输入。
	check("原始输入", input, "D1 C1 A2 B1 A1")
	check("Go 本地排序", localRank(slices.Clone(input), near), "A1 A2 B1 C1 D1")

	// 直接调用 rank，确保 Java 编译或通信失败时测试能暴露问题。
	ranked, err := a.ranker.rank(input, near)
	if err != nil {
		t.Fatal(err)
	}
	check("Java 同组穿插", ranked, "A1 B1 A2 C1 D1")

	// 同一个 Java 进程再接收一批数据。外镇的 C1 不应被拿来隔开同镇的 A1、A2。
	ranked, err = a.ranker.rank(Rows{input[1], input[2], input[4]}, near)
	if err != nil {
		t.Fatal(err)
	}
	check("没有同组替代卖家", ranked, "A1 A2 C1")
}

// 所有 HTTP 调用均在内存中完成。微信由 wxFixture 代替，模拟通知仍会经过验签和解密。
func TestLearnOrderJourney(t *testing.T) {
	a, _, _ := wxFixture(t, func(r *http.Request, _ Row) (int, Row) {
		if r.Method != "POST" || r.URL.Path != "/v3/combine-transactions/jsapi" {
			t.Fatalf("意外的微信调用 %s", r.URL.Path)
		}
		return 200, Row{"prepay_id": "lesson"}
	})
	// 复用测试里的木桌，假设它刚送审。save 会重建首页读取的商品快照。
	product := a.index.products["item"]
	product["status"] = "pending_review"
	a.save()
	observe := func(stage, stock, order string, visible int) {
		t.Helper()
		rows := feedItems(t, a, "")
		state := "未下单"
		if len(a.db["orders"]) != 0 {
			state = str(a.db["orders"][0]["status"])
		}
		t.Logf("%s → 库存 %s，首页 %d 件，订单 %s", stage, product["status"], len(rows), state)
		if product["status"] != stock || len(rows) != visible || state != order {
			t.Fatal("商品、首页与订单状态不一致")
		}
	}
	observe("卖家送审", "pending_review", "未下单", 0)
	session := deskLogin(t, a)
	deskCall(t, a, 200, "POST", "products/item", session, Row{"approved": true})
	observe("运营通过", "available", "未下单", 1)

	// 即使请求中传入了 1 分，创建订单时仍取数据库中木桌的 22000 分。
	create := func() Row {
		return result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item", "amount": 1})
	}
	first, second := create(), create()
	if first["id"] != second["id"] || len(a.db["orders"]) != 1 || num(first["amount"]) != 22000 {
		t.Fatal("重复下单或价格异常")
	}
	observe("买家重复点击下单", "reserved", "pending", 0)
	t.Logf("生成 %d 笔订单，金额 %d 分", len(a.db["orders"]), num(first["amount"]))

	result(t, a, 200, "POST", "/payments/prepay", "buyer", Row{"orderId": first["id"]})
	observe("拿到模拟预支付参数", "reserved", "pending", 0)
	paid := paidData(a.index.orders[str(first["id"])])
	for i := 0; i < 2; i++ {
		if notification(t, a, "payments", paid, false) != 204 {
			t.Fatal("模拟支付通知处理失败")
		}
		observe([]string{"首次模拟到账", "重复模拟通知"}[i], "sold", "paid", 0)
	}
}
