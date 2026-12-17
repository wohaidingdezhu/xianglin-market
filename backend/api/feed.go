package main

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

func (a *app) visible(r Row) bool {
	return r != nil && r["status"] != "pending_review" && r["status"] != "rejected" && (!a.live || r["sample"] != true)
}

func (a *app) products(q url.Values, available bool) Rows {
	rows := Rows{}
	term := strings.ToLower(strings.TrimSpace(q.Get("q")))
	for _, entry := range a.catalogue.Load().rows {
		r := entry.read()
		if available && r["status"] != "available" {
			continue
		}
		if c := q.Get("category"); c != "" && c != "all" && r["category"] != c {
			continue
		}
		if v := q.Get("village"); v != "" && v != "全部乡镇" && r["village"] != v {
			continue
		}
		if term == "" || strings.Contains(strings.ToLower(str(r["title"])+str(r["description"])+str(r["area"])), term) {
			rows = append(rows, r)
		}
	}
	mode := q.Get("sort")
	if available && mode != "latest" && mode != "price" {
		return a.ranker.recommend(rows, q.Get("near"))
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if mode == "price" && num(rows[i]["price"]) != num(rows[j]["price"]) {
			return num(rows[i]["price"]) < num(rows[j]["price"])
		}
		return num(rows[i]["createdAt"]) > num(rows[j]["createdAt"])
	})
	return rows
}

// 游标保存剩余商品的顺序，不保存价格或库存。下一页再按 ID 读取当前可见的商品。
type feedPage struct {
	ids   []string
	until time.Time
}

func (a *app) nextPage(ids []string) string {
	a.feedMu.Lock()
	defer a.feedMu.Unlock()
	now := time.Now()
	for k, p := range a.feeds {
		if now.After(p.until) || len(a.feeds) >= 512 {
			delete(a.feeds, k)
		}
	}
	next := token(16)
	a.feeds[next] = feedPage{ids, now.Add(10 * time.Minute)}
	return next
}

// 版本绑定当前目录、库存和筛选条件。返回首页时如果没有变化，不重新排序或丢弃已加载的页。
func (v *inventory) feedVersion(q url.Values) string {
	key := url.Values{}
	for _, k := range []string{"sort", "village", "category", "q", "near"} {
		key.Set(k, q.Get(k))
	}
	sum := sha256.Sum256([]byte(key.Encode()))
	return fmt.Sprintf("%s-%d-%x", v.epoch, v.stockVersion.Load(), sum[:12])
}

func (a *app) feed(q url.Values) Row {
	var ids []string
	var version string
	if cursor := q.Get("cursor"); cursor != "" {
		a.feedMu.Lock()
		p, ok := a.feeds[cursor]
		a.feedMu.Unlock()
		if !ok || time.Now().After(p.until) {
			fail(410, "这一页已更新，请刷新集市")
		}
		ids = p.ids
	} else {
		version = a.catalogue.Load().feedVersion(q)
		if q.Get("ifVersion") == version {
			return Row{"unchanged": true, "version": version}
		}
		rows := a.products(q, true)
		ids = make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, str(r["id"]))
		}
	}
	// 排序期间库存可能已变，按最新快照再核对一次。
	index := a.catalogue.Load().byID
	items := Rows{}
	next := ""
	for i, id := range ids {
		r := index[id].read()
		if r["status"] != "available" {
			continue
		}
		if len(items) == 12 {
			next = a.nextPage(ids[i:])
			break
		}
		items = append(items, public(r))
	}
	response := Row{"items": items, "nextCursor": next}
	if version != "" {
		response["version"] = version
	}
	return response
}
