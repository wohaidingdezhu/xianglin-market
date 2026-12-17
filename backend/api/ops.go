package main

import (
	"net/http"
	"os"
	"slices"
	"strings"
)

// 命令行凭据保留原有权限。浏览器使用单独的运营口令交换短期会话，
// 只允许审核和查询，不开放提交卖家证件、进件、退款申请或分账。
func (a *app) handleOps(r *http.Request, p string, b Row) Row {
	m := r.Method
	// 普通体验站不接收运营操作。免登录演示只能在隔离的内存实例中运行。
	if a.opsPreview {
		ensure(!a.live && a.file == "" && a.storage == nil, 404, "演示环境不匹配")
	} else {
		ensure(a.live, 404, "运营接口未开启")
	}
	// 请求头只区分调用入口，两条路径各自验证凭据。
	if r.Header.Get("X-Market-Desk") != "1" {
		key := os.Getenv("OPS_TOKEN")
		ensure(a.live && hasOpsKey(r, key), 401, "运营接口需要授权")
		if m == "GET" && p == "/ops/queue" {
			return a.queue()
		}
		if m == "POST" && strings.HasPrefix(p, "/ops/sellers/") {
			return a.submitSeller(strings.TrimPrefix(p, "/ops/sellers/"), b)
		}
		if m == "POST" && strings.HasPrefix(p, "/ops/products/") {
			return a.review(strings.TrimPrefix(p, "/ops/products/"), b, false)
		}
		fail(404, "运营命令不存在")
	}

	if !a.opsPreview {
		if result := a.authorizeDesk(r, p); result != nil {
			return result
		}
	}

	switch {
	case m == "GET" && p == "/ops/dashboard":
		return a.dashboard(r.URL.Query())
	case a.opsPreview && m == "POST" && p == "/ops/reset":
		a.seedDeskDemo()
		return Row{"ok": true}
	case m == "POST" && strings.HasPrefix(p, "/ops/products/"):
		return a.review(strings.TrimPrefix(p, "/ops/products/"), b, true)
	case m == "POST" && strings.HasPrefix(p, "/ops/reports/"):
		return a.resolveReport(strings.TrimPrefix(p, "/ops/reports/"), b)
	case m == "POST" && strings.HasPrefix(p, "/ops/sellers/") && strings.HasSuffix(p, "/refresh"):
		code := strings.TrimSuffix(strings.TrimPrefix(p, "/ops/sellers/"), "/refresh")
		u := a.db["users"].find("applicationCode", code)
		ensure(code != "" && u != nil, 404, "入驻申请不存在")
		ensure(u["onboardingStatus"] != "requested", 409, "需要先通过服务端提交资料")
		if a.opsPreview {
			a.syncDemoSeller(u)
		} else {
			a.onboard("/seller/onboarding/refresh", "POST", u)
		}
		return Row{"status": u["onboardingStatus"]}
	case m == "POST" && strings.HasPrefix(p, "/ops/orders/") && strings.HasSuffix(p, "/refund-status"):
		id := strings.TrimSuffix(strings.TrimPrefix(p, "/ops/orders/"), "/refund-status")
		o := a.index.orders[id]
		ensure(o != nil, 404, "订单不存在")
		ensure((o["status"] == "refund_issue" || o["status"] == "refunding") && str(o["refundNo"]) != "", 409, "当前没有可查询的原退款单")
		defer a.begin("order:" + id)()
		if a.opsPreview {
			a.set(o, "refunded")
		} else {
			ensure(o["paymentMode"] == "wechat", 409, "订单环境不一致")
			ensure(a.queryRefund(o) || o["status"] == "refunded", 409, "微信暂无退款记录，请核实分账回退和原退款单")
		}
		return Row{"status": o["status"]}
	}
	fail(404, "运营操作不存在")
	return nil
}

func (a *app) review(id string, b Row, web bool) Row {
	v := a.index.products[id]
	approve, ok := b["approved"].(bool)
	ensure(v != nil && ok, 400, "请确认商品与审核结果")
	ensure(v["status"] == "pending_review", 409, "该商品已处理，请刷新")
	reason := ""
	if approve {
		ensure(canCollect(a.db["users"].find("id", v["sellerId"])), 409, "卖家尚未开通收款")
		v["status"] = "available"
	} else {
		reason = "商品未通过上架审核，请核实发布信息后重新提交。"
		if web || b["reason"] != nil {
			reason = text(b, "reason", 4, 160)
		}
		v["status"] = "rejected"
	}
	v["reviewReason"] = reason
	v["reviewedAt"] = now()
	a.commit(writeSet{products: Rows{v}})
	return Row{"id": id, "status": v["status"]}
}

// 列表提示和提交都调用同一规则。审核期间可能有人下单，提交时仍需在锁内重查。
func (a *app) canRemove(item Row) bool {
	return item["status"] == "available" && a.index.pending[str(item["id"])] == nil
}

func (a *app) resolveReport(id string, b Row) Row {
	report := a.db["reports"].find("id", id)
	ensure(report != nil, 404, "举报记录不存在")
	ensure(report["handledAt"] == nil, 409, "举报已处理，请刷新")
	reason := text(b, "reason", 4, 160)
	action := str(b["resolution"])
	ensure(action == "dismiss" || action == "remove", 400, "请选择处理结果")
	// 同一次提交同时写入处理结论和商品状态，不能先标记已处理再尝试下架。
	change := writeSet{replace: []string{"reports"}}
	if action == "remove" {
		item := a.index.products[str(report["productId"])]
		ensure(a.canRemove(item), 409, "仅可下架在售且未被预订的商品")
		item["status"], item["reviewedAt"], item["reviewReason"] = "rejected", now(), reason
		change.products = Rows{item}
	}
	report["handledAt"], report["resolution"], report["note"] = now(), action, reason
	a.commit(change)
	return Row{"id": id, "status": action}
}

func (a *app) queue() Row {
	apps, ls, issues := Rows{}, Rows{}, Rows{}
	for _, u := range a.db["users"] {
		if u["applicationCode"] != nil {
			apps = append(apps, application(u))
		}
	}
	for _, r := range a.db["products"] {
		if r["status"] == "pending_review" {
			ls = append(ls, public(r))
		}
	}
	for _, o := range a.db["orders"] {
		if slices.Contains([]string{"refunding", "refund_issue", "settling", "shipping"}, str(o["status"])) {
			issues = append(issues, Row{"id": o["id"], "status": o["status"], "updatedAt": o["updatedAt"]})
		}
	}
	return Row{"applications": apps, "listings": ls, "paymentIssues": issues}
}
