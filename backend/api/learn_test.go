package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// 默认只输出到终端。构建学习页时附加此参数，每课生成一个文件。
// 只记录明确挑选的教学字段，避免把完整订单、登录凭据或签名传给网页。
var learnOut = flag.String("learn-out", "", "学习回放的输出目录")

type frame struct {
	Step   string   `json:"step"`
	Values []string `json:"values"`
}
type replay []frame

func (r *replay) record(t *testing.T, step string, values ...string) {
	t.Helper()
	t.Logf("%s → %s", step, strings.Join(values, " · "))
	*r = append(*r, frame{step, values})
}

func exportLesson(t *testing.T, cases []replay) {
	t.Helper()
	if len(cases) != 2 || len(cases[0]) == 0 || len(cases[0]) != len(cases[1]) {
		t.Fatal("两组对照必须有相同的步骤数")
	}
	for i, v := range cases[0] {
		other := cases[1][i]
		if v.Step != other.Step || len(v.Values) != len(other.Values) {
			t.Fatalf("第 %d 步对照不一致", i+1)
		}
	}
	if *learnOut == "" {
		return
	}
	data, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*learnOut, t.Name()+".json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// 只改 B1 所在乡镇，让两种排序处理完全相同的一组候选商品。
func TestLearnRanking(t *testing.T) {
	a := fixture(t, false)
	const near = "青山镇"
	var cases []replay
	for _, experiment := range []struct{ village, local, java string }{
		{near, "A1 A2 B1 C1 D1", "A1 B1 A2 C1 D1"},
		{"溪口镇", "A1 A2 C1 B1 D1", "A1 A2 C1 B1 D1"},
	} {
		t.Logf("B1 在%s，浏览者在%s", experiment.village, near)
		// A1、A2 来自同一卖家。C1 虽然更新，却来自外镇。D1 是示例。
		input := Rows{
			{"id": "D1", "sellerId": "D", "createdAt": 60, "village": near, "sample": true},
			{"id": "C1", "sellerId": "C", "createdAt": 50, "village": "溪口镇"},
			{"id": "A2", "sellerId": "A", "createdAt": 30, "village": near},
			{"id": "B1", "sellerId": "B", "createdAt": 20, "village": experiment.village},
			{"id": "A1", "sellerId": "A", "createdAt": 40, "village": near},
		}
		var run replay
		check := func(step string, rows Rows, want string) {
			t.Helper()
			ids := make([]string, 0, len(rows))
			for _, p := range rows {
				ids = append(ids, str(p["id"]))
			}
			run.record(t, step, ids...)
			if strings.Join(ids, " ") != want {
				t.Fatalf("预期顺序 %s", want)
			}
		}
		check("原始输入", input, "D1 C1 A2 B1 A1")
		// localRank 原地移动切片中的元素，复制后再排，保留 Java 的输入顺序。
		check("Go 本地排序", localRank(slices.Clone(input), near), experiment.local)
		// 直接调用 rank，让 Java 编译或通信失败能被测试发现。
		ranked, err := a.ranker.rank(input, near)
		if err != nil {
			t.Fatal(err)
		}
		check("Java 同组穿插", ranked, experiment.java)
		cases = append(cases, run)
	}
	exportLesson(t, cases)
}

// 所有 HTTP 调用都在内存中完成，模拟微信通知仍经过项目的验签与解密逻辑。
func TestLearnOrderJourney(t *testing.T) {
	var cases []replay
	for _, amount := range []int{22000, 21999} {
		t.Logf("模拟通知金额 %d 分，木桌标价 22000 分", amount)
		a, _, _ := wxFixture(t, func(r *http.Request, _ Row) (int, Row) {
			if r.Method != "POST" || r.URL.Path != "/v3/combine-transactions/jsapi" {
				t.Fatalf("意外的微信调用 %s", r.URL.Path)
			}
			return 200, Row{"prepay_id": "lesson"}
		})
		var run replay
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
			run.record(t, stage, str(product["status"]), state, fmt.Sprintf("%d 件", len(rows)))
			if product["status"] != stock || len(rows) != visible || state != order {
				t.Fatal("库存、首页与订单不一致")
			}
		}
		observe("卖家送审", "pending_review", "未下单", 0)
		session := deskLogin(t, a)
		deskCall(t, a, 200, "POST", "products/item", session, Row{"approved": true})
		observe("运营通过", "available", "未下单", 1)

		// 请求故意写 1 分，服务端必须使用数据库里的金额。
		create := func() Row {
			return result(t, a, 201, "POST", "/orders", "buyer", Row{"productId": "item", "amount": 1})
		}
		first, second := create(), create()
		if first["id"] != second["id"] || len(a.db["orders"]) != 1 || num(first["amount"]) != 22000 {
			t.Fatal("重复下单或价格异常")
		}
		observe("重复下单", "reserved", "pending", 0)
		t.Logf("生成 %d 笔订单，金额 %d 分", len(a.db["orders"]), num(first["amount"]))
		result(t, a, 200, "POST", "/payments/prepay", "buyer", Row{"orderId": first["id"]})
		observe("拿到预支付参数", "reserved", "pending", 0)

		paid := paidData(a.index.orders[str(first["id"])])
		objects(paid["sub_orders"])[0]["amount"] = Row{"total_amount": amount, "currency": "CNY"}
		for _, step := range []string{"首次通知", "重复通知"} {
			code := notification(t, a, "payments", paid, false)
			if amount == 22000 {
				if code != 204 {
					t.Fatalf("正确金额应被接收，收到 %d", code)
				}
				observe(step, "sold", "paid", 0)
			} else {
				if code != 400 {
					t.Fatalf("错误金额应被拒绝，收到 %d", code)
				}
				observe(step, "reserved", "pending", 0)
			}
		}
		cases = append(cases, run)
	}
	exportLesson(t, cases)
}
