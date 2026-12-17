package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestMessageThreadsAndConversationPages(t *testing.T) {
	checkConversation(t, false)
}
func TestSQLiteMessageThreadsAndConversationPages(t *testing.T) {
	checkConversation(t, true)
}
func checkConversation(t *testing.T, onDisk bool) {
	a, _, _ := wxFixture(t, nil)
	for i := 0; i < 34; i++ {
		a.db["messages"] = append(a.db["messages"], Row{"id": fmt.Sprint(i), "productId": "item", "senderId": "buyer", "receiverId": "seller", "text": "询价"})
	}
	a.db["messages"] = append(a.db["messages"],
		Row{"id": "other", "productId": "item", "senderId": "visitor", "receiverId": "seller", "text": "另一个买家"},
		Row{"id": "private", "productId": "item", "senderId": "visitor", "receiverId": "third", "text": "无关会话"},
	)
	if onDisk {
		persistFixture(t, a)
	}
	result(t, a, 201, "POST", "/messages", "seller", Row{"productId": "item", "receiverId": "buyer", "text": "明天自提"})
	status, raw := call(a, "GET", "/messages?view=threads", "seller", nil)
	var threads Rows
	if status != 200 || json.Unmarshal(raw, &threads) != nil || len(threads) != 2 || threads[0]["peerId"] != "buyer" || threads[0]["text"] != "明天自提" || threads[1]["peerId"] != "visitor" {
		t.Fatalf("thread ordering and visibility %s", raw)
	}
	chat := "/messages?view=chat&productId=item"
	first := result(t, a, 200, "GET", chat+"&peerId=buyer", "seller", nil)
	rows := objects(first["items"])
	if len(rows) != 30 || first["before"] != "5" || rows[0]["id"] != "5" || rows[29]["mine"] != true {
		t.Fatal("recent messages")
	}
	result(t, a, 201, "POST", "/messages", "buyer", Row{"productId": "item", "text": "好的"})
	older := result(t, a, 200, "GET", chat+"&peerId=buyer&before=5", "seller", nil)
	rows = objects(older["items"])
	if len(rows) != 5 || older["before"] != "" || rows[0]["id"] != "0" || rows[4]["id"] != "4" {
		t.Fatal("unstable history")
	}
	result(t, a, 410, "GET", chat+"&peerId=buyer&before=other", "seller", nil)
	result(t, a, 410, "GET", chat+"&peerId=visitor&before=other", "buyer", nil)
	if len(objects(result(t, a, 200, "GET", chat, "seller", nil)["items"])) != 0 {
		t.Fatal("seller mixed chats")
	}
}
