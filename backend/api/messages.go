package main

import (
	"net/url"
	"slices"
)

func messageView(m, u Row) Row {
	o := copyRow(m, "senderId", "receiverId")
	mine := m["senderId"] == u["id"]
	o["mine"] = mine
	if mine {
		o["peerId"] = m["receiverId"]
	} else {
		o["peerId"] = m["senderId"]
	}
	return o
}

// 以商品和对方账号共同区分会话。同一个卖家收到不同买家的咨询时，聊天记录相互独立。
func (a *app) messages(u Row, q url.Values) any {
	view := q.Get("view")
	ensure(view == "" || view == "threads" || view == "chat", 400, "未知消息视图")
	product, peer, before := q.Get("productId"), q.Get("peerId"), q.Get("before")
	if view == "chat" {
		item := a.index.products[product]
		ensure(item != nil, 404, "物品不存在")
		if item["sellerId"] != u["id"] {
			peer = str(item["sellerId"])
		}
	}
	if a.onDiskMessages() {
		return a.storage.messages(u, view, product, peer, before)
	}
	seen := map[[2]string]bool{}
	list := Rows{}
	messages := a.db["messages"]
	// 从最后一条往前查。只有当前会话里的消息 ID 才能用作翻页起点。
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		other := m["senderId"]
		if other == u["id"] {
			other = m["receiverId"]
		} else if m["receiverId"] != u["id"] {
			continue
		}
		switch view {
		case "threads":
			key := [2]string{str(m["productId"]), str(other)}
			if seen[key] {
				continue
			}
			seen[key] = true
		case "chat":
			if m["productId"] != product || other != peer {
				continue
			}
			if before != "" {
				if m["id"] == before {
					before = ""
				}
				continue
			}
			if len(list) == 30 {
				slices.Reverse(list)
				return Row{"items": list, "before": list[0]["id"]}
			}
		}
		list = append(list, messageView(m, u))
	}
	if view == "threads" {
		return list
	}
	slices.Reverse(list)
	if view == "chat" {
		ensure(before == "", 410, "消息已更新，请重新打开会话")
		return Row{"items": list, "before": ""}
	}
	return list // 保留早期客户端的时间正序接口。
}

func (a *app) onDiskMessages() bool {
	return a.storage != nil && a.storage.rows
}

func (a *app) canReply(seller, product, buyer string) bool {
	if a.onDiskMessages() {
		ok, err := a.storage.canReply(seller, product, buyer)
		ensure(err == nil, 503, "消息暂不可用")
		return ok
	}
	return slices.ContainsFunc(a.db["messages"], func(m Row) bool {
		return m["productId"] == product && m["senderId"] == buyer && m["receiverId"] == seller
	})
}

func (a *app) sendMessage(u, b Row) Row {
	item := a.index.products[str(b["productId"])]
	ensure(a.visible(item), 404, "物品不存在")
	peer := item["sellerId"]
	if peer == u["id"] {
		peer = str(b["receiverId"])
		ok := a.canReply(str(u["id"]), str(item["id"]), str(peer))
		ensure(ok, 403, "只能回复已有的咨询")
	}
	msg := Row{"id": token(16), "productId": item["id"], "title": item["title"], "senderId": u["id"], "receiverId": peer, "sender": u["name"], "text": text(b, "text", 1, 500), "createdAt": now()}
	if !a.onDiskMessages() {
		a.db["messages"] = append(a.db["messages"], msg)
	}
	a.commit(writeSet{messages: Rows{msg}})
	return messageView(msg, u)
}
