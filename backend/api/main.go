package main

import (
	"bufio"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	// 演示工作台从独立入口启动，不加载 .env、用户数据库或微信密钥。
	if len(os.Args) > 1 && os.Args[1] == "ops-demo" {
		runDeskDemo()
		return
	}
	if f, e := os.Open(".env"); e == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			s := strings.SplitN(sc.Text(), "=", 2)
			if len(s) == 2 && !strings.HasPrefix(s[0], "#") {
				if _, ok := os.LookupEnv(s[0]); !ok {
					os.Setenv(s[0], strings.TrimSpace(s[1]))
				}
			}
		}
		f.Close()
	}
	if len(os.Args) > 1 && os.Args[1] == "ops" {
		runOperator(os.Args[2:])
		return
	}
	live := env("PAYMENT_MODE", "demo") == "wechat"
	if os.Getenv("NODE_ENV") == "production" && !live {
		log.Fatal("生产环境需使用微信支付")
	}
	file := env("DEMO_DB_PATH", ".data/store.json")
	if live {
		file = env("APP_DB_PATH", ".data/live.sqlite")
	}
	a := newApp(live, file)
	defer a.close()
	a.wx = newWechat(live)
	if live {
		go a.sweep()
	}
	addr := env("APP_HOST", "127.0.0.1") + ":" + env("PORT", "3210")
	fmt.Println("乡邻集", addr)
	log.Fatal((&http.Server{Addr: addr, Handler: a, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}
