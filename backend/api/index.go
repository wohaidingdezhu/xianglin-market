package main

import "sync/atomic"

// 交易索引指向受 a.mu 保护的业务记录，不向公开浏览接口暴露。
type tradeIndex struct {
	products, orders, pending map[string]Row
	byUser                    map[string]Rows
}

func (a *app) rebuildIndexes() {
	a.rebuildOrders()
	a.snapshotListings()
}

func (a *app) rebuildOrders() {
	a.index.orders = make(map[string]Row, len(a.db["orders"]))
	a.index.pending = map[string]Row{}
	a.index.byUser = map[string]Rows{}
	for _, o := range a.db["orders"] {
		a.index.track(o)
	}
}

func (idx *tradeIndex) track(o Row) {
	id, product := str(o["id"]), str(o["productId"])
	if idx.orders[id] == nil {
		for _, key := range []string{"buyerId", "sellerId"} {
			user := str(o[key])
			idx.byUser[user] = append(idx.byUser[user], o)
		}
	}
	idx.orders[id] = o
	if o["status"] == "pending" {
		idx.pending[product] = o
	} else if idx.pending[product]["id"] == id {
		delete(idx.pending, product)
	}
}

// 公开请求不持有业务锁。商品索引在发布后结构不变，单件库存变动时只交换该件的副本。
type listingRef struct{ value atomic.Pointer[Row] }

func (p *listingRef) read() Row {
	if p == nil {
		return nil
	}
	return *p.value.Load()
}

type inventory struct {
	epoch        string
	stockVersion atomic.Uint64
	rows         []*listingRef
	byID         map[string]*listingRef
	// 仅供登录用户查看自己的发布，包含待审和未通过的物品。
	byOwner map[string][]*listingRef
}

func (a *app) refreshStock(product Row) bool {
	view := a.catalogue.Load()
	entry := view.byID[str(product["id"])]
	if entry == nil {
		return false
	}
	row := copyRow(product)
	entry.value.Store(&row)
	view.stockVersion.Add(1)
	return true
}

func (a *app) snapshotListings() {
	sellers := make(map[string]bool)
	if a.live {
		for _, u := range a.db["users"] {
			sellers[str(u["id"])] = canCollect(u)
		}
	}
	n := len(a.db["products"])
	a.index.products = make(map[string]Row, n)
	view := &inventory{epoch: token(12), rows: make([]*listingRef, 0, n), byID: make(map[string]*listingRef, n), byOwner: map[string][]*listingRef{}}
	for _, p := range a.db["products"] {
		id, owner := str(p["id"]), str(p["sellerId"])
		a.index.products[id] = p
		row := copyRow(p)
		if a.live && !sellers[owner] && row["status"] == "available" {
			row["status"] = "paused"
		}
		entry := &listingRef{}
		entry.value.Store(&row)
		view.byOwner[owner] = append(view.byOwner[owner], entry)
		if !a.visible(p) || a.live && !sellers[owner] {
			continue
		}
		view.rows = append(view.rows, entry)
		view.byID[id] = entry
	}
	a.catalogue.Store(view)
}
