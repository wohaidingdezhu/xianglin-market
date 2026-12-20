package main

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestOnlyLessonAssetsAreServed(t *testing.T) {
	// 故意放入一个额外文件，确认目录中存在的文件也不能随意下载。
	handler := lessonHandler(fstest.MapFS{
		"index.html": {Data: []byte("home")},
		"app.js":     {Data: []byte("script")},
		"app.css":    {Data: []byte("style")},
		"data.json":  {Data: []byte("extra")},
	})
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/", 200, "home"},
		{"GET", "/app.js", 200, "script"},
		{"GET", "/app.css", 200, "style"},
		{"GET", "/data.json", 404, ""},
		{"GET", "/api/feed", 404, ""},
		{"POST", "/", 405, ""},
		{"POST", "/api/orders", 404, ""},
	} {
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, httptest.NewRequest(tc.method, tc.path, nil))
		if res.Code != tc.status || tc.status == 200 && res.Body.String() != tc.body {
			t.Errorf("%s %s 返回 %d %q", tc.method, tc.path, res.Code, res.Body.String())
		}
	}
}
