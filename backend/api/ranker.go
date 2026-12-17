package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"os/exec"
	"sort"
	"sync"
	"time"
)

type rankProcess struct {
	mu      sync.Mutex
	retryAt time.Time
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     io.ReadCloser
}

func (r *rankProcess) stop() {
	if r.cmd != nil {
		r.in.Close()
		r.cmd.Process.Kill()
		r.cmd.Wait()
		r.cmd = nil
	}
}

// Java 只负责推荐。进程正忙、无响应或故障时，首页仍可用本地排序。
func (r *rankProcess) recommend(rows Rows, near string) Rows {
	if len(rows) < 2 {
		return rows
	}
	if r.mu.TryLock() {
		defer r.mu.Unlock()
		if time.Now().After(r.retryAt) {
			sorted, err := r.rank(rows, near)
			if err == nil {
				return sorted
			}
			r.stop()
			r.retryAt = time.Now().Add(10 * time.Second)
			log.Printf("推荐排序暂时切换到本地: %v", err)
		}
	}
	return localRank(rows, near)
}

// localRank 就地排序。优先级和 Java 的第一轮排序一致，省去同卖家穿插步骤。
// rows 是本次请求的候选切片，只改变行的顺序，不改动只读快照中的商品字段。
func localRank(rows Rows, near string) Rows {
	sort.SliceStable(rows, func(i, j int) bool {
		left, right := rows[i], rows[j]
		if sample := left["sample"] == true; sample != (right["sample"] == true) {
			return !sample
		}
		if local := left["village"] == near; local != (right["village"] == near) {
			return local
		}
		return num(left["createdAt"]) > num(right["createdAt"])
	})
	return rows
}

func (r *rankProcess) rank(rows Rows, near string) (Rows, error) {
	if len(rows) == 0 {
		return Rows{}, nil
	}
	if r.cmd == nil {
		cmd := exec.Command("java", "-cp", env("FEED_CLASSPATH", ".build"), "FeedRanker")
		in, e := cmd.StdinPipe()
		if e != nil {
			return nil, e
		}
		out, e := cmd.StdoutPipe()
		if e != nil {
			return nil, e
		}
		if e = cmd.Start(); e != nil {
			return nil, e
		}
		r.cmd = cmd
		r.in = in
		r.out = out
	}
	var buf bytes.Buffer
	buf.WriteByte(0) // 推荐模式，对应 FeedRanker.RECOMMENDED
	binary.Write(&buf, binary.BigEndian, int32(len(rows)))
	// 与 FeedRanker.main 约定使用大端序。卖家只在本次请求内编号，
	// Java 只需知道哪些商品属于同一人，返回的也是输入下标。
	sellers := map[string]int32{}
	for _, v := range rows {
		s := str(v["sellerId"])
		if _, ok := sellers[s]; !ok {
			sellers[s] = int32(len(sellers))
		}
		binary.Write(&buf, binary.BigEndian, sellers[s])
		binary.Write(&buf, binary.BigEndian, v["sample"] == true)
		binary.Write(&buf, binary.BigEndian, v["village"] == near)
		binary.Write(&buf, binary.BigEndian, num(v["createdAt"]))
		binary.Write(&buf, binary.BigEndian, num(v["price"]))
	}
	// 约束管道的写入和读取时间。捕获当前进程，避免误杀下一次启动的实例。
	process := r.cmd.Process
	timer := time.AfterFunc(time.Second, func() { _ = process.Kill() })
	defer timer.Stop()
	if _, e := r.in.Write(buf.Bytes()); e != nil {
		return nil, e
	}
	ids := make([]int32, len(rows))
	if e := binary.Read(r.out, binary.BigEndian, ids); e != nil {
		return nil, e
	}
	sorted := make(Rows, 0, len(rows))
	// 必须恰好是 0..n-1 的一个排列，越界或重复都会让本次排序回退到 Go。
	seen := make([]bool, len(rows))
	for _, i := range ids {
		if i < 0 || int(i) >= len(rows) || seen[i] {
			return nil, fmt.Errorf("invalid catalogue position")
		}
		seen[i] = true
		sorted = append(sorted, rows[i])
	}
	return sorted, nil
}
