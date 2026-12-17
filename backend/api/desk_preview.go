package main

import (
	"fmt"
	"log"
	"net/http"
	"time"
)

func runDeskDemo() {
	a := newApp(false, "")
	a.opsPreview = true
	a.seedDeskDemo()
	addr := "127.0.0.1:" + env("OPS_DEMO_PORT", "3212")
	fmt.Printf("乡邻集运营演示 http://%s/ops/\n", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: a, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}

// 此入口只使用本地虚构记录，不读取正式库、上传目录或微信配置。
func (a *app) seedDeskDemo() {
	if !a.opsPreview || a.live || a.file != "" {
		panic("invalid demo configuration")
	}
	a.db = emptyData()
	base := now()
	for i, p := range catalog.Products {
		user := a.db["users"].find("id", p["sellerId"])
		if user == nil {
			user = Row{"id": p["sellerId"], "name": p["seller"], "village": p["village"], "applicationCode": fmt.Sprintf("XL-S-DEMO-%04d", i+1), "appliedAt": base - int64(i+1)*2700000, "onboardingStatus": "approved", "subMchid": "mock"}
			if p["id"] == "washer" {
				user["onboardingStatus"] = "submitted"
				delete(user, "subMchid")
			}
			a.db["users"] = append(a.db["users"], user)
		}
		item := copyRow(p)
		item["createdAt"] = base - int64(i*13+4)*60000
		if i < 5 {
			item["status"] = "pending_review"
		}
		a.db["products"] = append(a.db["products"], item)
	}
	a.db["users"] = append(a.db["users"], Row{"id": "user_demo", "name": "晓梅", "village": "溪口镇", "applicationCode": "XL-S-DEMO-0012", "appliedAt": base - 810000, "onboardingStatus": "requested"})
	for i, status := range []string{"refund_issue", "refund_requested", "settling", "completed"} {
		p := catalog.Products[i]
		order := Row{"id": fmt.Sprintf("XL-DEMO-%04d", i+1), "title": p["title"], "image": p["image"], "sellerId": p["sellerId"], "amount": p["price"], "status": status, "updatedAt": base - int64(i+1)*1440000}
		if status == "refund_issue" {
			order["refundNo"] = "R-DEMO-0001"
		}
		a.db["orders"] = append(a.db["orders"], order)
	}
	a.db["reports"] = Rows{{"id": "DEMO-RP-001", "productId": "lamp", "reason": "实物的灯罩有裂痕，卖家在描述里没有说明。", "createdAt": base - 1080000}, {"id": "DEMO-RP-002", "productId": "pot", "reason": "看起来和昨天发布的花盆是同一件，请帮忙核实。", "createdAt": base - 2280000}}
	a.rebuildIndexes()
}

func (a *app) syncDemoSeller(u Row) {
	ensure(a.opsPreview && !a.live, 404, "不可用")
	u["onboardingStatus"] = "approved"
	u["subMchid"] = "mock"
	a.save("users")
}
