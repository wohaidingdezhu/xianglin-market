// 源码课堂是独立的本地静态服务。只提供构建好的三个文件，没有执行命令或读取用户库的接口。
package main

import (
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

// 即使输出目录中还有别的文件，HTTP 也只接收这三个路径。
func lessonHandler(files fs.FS) http.Handler {
	mux := http.NewServeMux()
	for path, file := range map[string]string{"/{$}": "index.html", "/app.js": "app.js", "/app.css": "app.css"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'")
			http.ServeFileFS(w, r, files, file)
		})
	}
	return mux
}

func main() {
	server := &http.Server{
		Addr:              "127.0.0.1:3214",
		Handler:           lessonHandler(os.DirFS(".build/learning")),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("乡邻集 · 源码课堂  http://%s/", server.Addr)
	log.Fatal(server.ListenAndServe())
}
