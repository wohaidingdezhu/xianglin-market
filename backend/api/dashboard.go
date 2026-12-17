package main

import (
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const deskPageSize = 6

// 运营列表只返回当前页需要的字段，不转发用户资料、签约链接、举报人或商户密钥。
type deskItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	At          int64  `json:"at"`
	Seller      string `json:"seller,omitempty"`
	Village     string `json:"village,omitempty"`
	Area        string `json:"area,omitempty"`
	Image       string `json:"image,omitempty"`
	Amount      int64  `json:"amount,omitempty"`
	Description string `json:"description,omitempty"`
	Condition   string `json:"condition,omitempty"`
	Reason      string `json:"reason,omitempty"`
	RefundNo    string `json:"refundNo,omitempty"`
	CanCollect  bool   `json:"canCollect"`
	CanRemove   bool   `json:"canRemove"`
}

func productInfo(item Row) deskItem {
	return deskItem{
		ID: str(item["id"]), Title: str(item["title"]), Status: str(item["status"]), At: num(item["createdAt"]),
		Seller: str(item["seller"]), Village: str(item["village"]), Area: str(item["area"]), Image: imageURL(item),
		Amount: num(item["price"]), Description: str(item["description"]), Condition: str(item["condition"]), Reason: str(item["reviewReason"]),
	}
}

func (a *app) dashboard(q url.Values) Row {
	section, filter := q.Get("section"), q.Get("filter")
	if section == "" {
		section = "products"
	}
	if filter == "" {
		filter = "todo"
	}
	ensure(slices.Contains([]string{"products", "sellers", "orders", "reports"}, section) && slices.Contains([]string{"todo", "done", "all"}, filter), 400, "筛选项不存在")
	page, _ := strconv.Atoi(q.Get("page"))
	term := strings.ToLower(strings.TrimSpace(q.Get("q")))
	ensure(len(term) <= 320, 400, "搜索内容过长")
	counts := map[string]int{"products": 0, "sellers": 0, "orders": 0, "reports": 0}
	entries := []deskItem{}
	include := func(name string, pending bool) bool {
		if pending {
			counts[name]++
		}
		return name == section && (filter == "all" || (filter == "todo") == pending)
	}
	users := map[string]Row{}
	for _, u := range a.db["users"] {
		if section == "products" || section == "orders" {
			users[str(u["id"])] = u
		}
		status := str(u["onboardingStatus"])
		if str(u["applicationCode"]) != "" && include("sellers", status != "approved") {
			entries = append(entries, deskItem{ID: str(u["applicationCode"]), Title: str(u["name"]), Status: status, At: num(u["appliedAt"]), Village: str(u["village"]), CanCollect: canCollect(u)})
		}
	}
	for _, p := range a.db["products"] {
		if include("products", p["status"] == "pending_review") {
			item := productInfo(p)
			item.CanCollect = canCollect(users[str(p["sellerId"])])
			if !item.CanCollect && item.Status == "available" {
				item.Status = "paused"
			}
			entries = append(entries, item)
		}
	}
	for _, o := range a.db["orders"] {
		status := str(o["status"])
		if include("orders", slices.Contains([]string{"refund_requested", "refunding", "refund_issue", "shipping", "settling"}, status)) {
			t := num(o["updatedAt"])
			if t == 0 {
				t = num(o["createdAt"])
			}
			entries = append(entries, deskItem{ID: str(o["id"]), Title: str(o["title"]), Status: status, At: t,
				Amount: num(o["amount"]), Seller: str(users[str(o["sellerId"])]["name"]), Image: imageURL(o), RefundNo: str(o["refundNo"])})
		}
	}
	for _, report := range a.db["reports"] {
		if include("reports", report["handledAt"] == nil) {
			product := a.index.products[str(report["productId"])]
			item := productInfo(product)
			item.CanRemove = a.canRemove(product)
			if product == nil {
				item.Title = "原商品已移除"
				item.Image = ""
			}
			item.ID = str(report["id"])
			item.At = num(report["createdAt"])
			item.Status = str(report["resolution"])
			if item.Status == "" {
				item.Status = "open"
			}
			item.Description = str(report["reason"])
			item.Reason = str(report["note"])
			entries = append(entries, item)
		}
	}
	// deskItem 只含值类型。脱离业务记录后再做文本搜索、排序和分页，避免拖慢下单。
	preview := a.opsPreview
	return outsideStore(a, func() Row { return deskPage(entries, counts, term, page, preview) })
}

func deskPage(entries []deskItem, counts map[string]int, term string, page int, preview bool) Row {
	if term != "" {
		entries = slices.DeleteFunc(entries, func(v deskItem) bool {
			fields := []string{v.ID, v.Title, v.Seller, v.Village, v.Area, v.RefundNo}
			return !strings.Contains(strings.ToLower(strings.Join(fields, " ")), term)
		})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At > entries[j].At })
	total := len(entries)
	page = max(1, min(page, (total+deskPageSize-1)/deskPageSize))
	start := (page - 1) * deskPageSize
	// 不让慢客户端在发送六条记录时持有整份切片。
	items := slices.Clone(entries[start:min(start+deskPageSize, total)])
	return Row{"preview": preview, "counts": counts, "items": items, "total": total, "page": page, "pageSize": deskPageSize}
}
