package main

import (
	"fmt"
	"path/filepath"
	"testing"
)

// 每个场景使用独立临时库。只走本地下单和消息处理，不连接微信。
func BenchmarkMarketStorage(b *testing.B) {
	for _, size := range []int{100, 5000} {
		for _, op := range []string{"reserve", "message", "chat"} {
			b.Run(fmt.Sprintf("%s/%d", op, size), func(b *testing.B) {
				b.Setenv("WX_APP_ID", "fixture")
				a := newApp(true, filepath.Join(b.TempDir(), "market.sqlite"))
				b.Cleanup(a.close)
				a.wx = &wechat{}
				a.db["users"] = Rows{{"id": "buyer", "name": "买家"}, {"id": "seller", "onboardingStatus": "approved", "subMchid": "100002"}}
				a.db["sessions"] = Rows{{"userId": "buyer", "token": "buyer", "scope": "fixture", "expiresAt": now() + 3600000}}
				for i := 0; i < size; i++ {
					id := fmt.Sprint(i)
					p := copyRow(catalog.Products[i%len(catalog.Products)])
					p["id"], p["sellerId"], p["status"], p["sample"] = id, "seller", "available", false
					a.db["products"] = append(a.db["products"], p)
					a.db["orders"] = append(a.db["orders"], Row{"id": "order" + id, "productId": id, "buyerId": "past", "sellerId": "seller", "status": "cancelled", "amount": 22000, "title": "二手木桌", "paymentMode": "wechat"})
					a.db["messages"] = append(a.db["messages"], Row{"id": "m" + id, "productId": id, "senderId": "buyer", "receiverId": "seller", "text": "请问这件商品还可以自提吗？"})
				}
				a.save()
				productID := fmt.Sprint(size - 1)
				request := Row{"productId": productID, "text": "明天可以取吗"}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					switch op {
					case "reserve":
						code, _ := call(a, "POST", "/orders", "buyer", request)
						if code != 201 {
							b.Fatal(code)
						}
						b.StopTimer()
						a.setInventory(a.db["orders"][len(a.db["orders"])-1], "cancelled", "available")
						b.StartTimer()
					case "message":
						if code, _ := call(a, "POST", "/messages", "buyer", request); code != 201 {
							b.Fatal(code)
						}
					case "chat":
						if code, _ := call(a, "GET", "/messages?view=chat&productId="+productID, "buyer", nil); code != 200 {
							b.Fatal(code)
						}
					}
				}
			})
		}
	}
}
