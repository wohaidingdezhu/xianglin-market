package main

import (
	"database/sql"
	"errors"
	"slices"
)

// 收件和发件各用一个复合索引。只对当前会话的两个方向归并，额外取一条判断有无下一页。
const historyQuery = `
	SELECT payload,seq FROM market_messages
	WHERE sender=?1 AND product=?2 AND recipient=?3 AND seq<?4
	UNION ALL
	SELECT payload,seq FROM market_messages
	WHERE recipient=?1 AND product=?2 AND sender=?3 AND seq<?4
	ORDER BY seq DESC LIMIT 31`

const threadsQuery = `
	WITH latest AS (
		SELECT product,recipient AS peer,MAX(seq) AS last FROM market_messages WHERE sender=?1 GROUP BY product,recipient
		UNION ALL
		SELECT product,sender AS peer,MAX(seq) AS last FROM market_messages WHERE recipient=?1 GROUP BY product,sender
	)
	SELECT payload FROM market_messages
	WHERE seq IN (SELECT MAX(last) FROM latest GROUP BY product,peer) ORDER BY seq DESC`

func (s *sqliteStore) canReply(seller, product, buyer string) (bool, error) {
	var found bool
	err := s.conn.QueryRow("SELECT EXISTS(SELECT 1 FROM market_messages WHERE sender=? AND product=? AND recipient=?)", buyer, product, seller).Scan(&found)
	return found, err
}

func (s *sqliteStore) messages(u Row, view, product, peer, before string) any {
	id := str(u["id"])
	var rows Rows
	var err error
	switch view {
	case "chat":
		var end int64 = 1<<63 - 1
		if before != "" {
			err = s.conn.QueryRow(`SELECT seq FROM market_messages WHERE id=?1 AND product=?2
				AND ((sender=?3 AND recipient=?4) OR (sender=?4 AND recipient=?3))`, before, product, id, peer).Scan(&end)
			ensure(!errors.Is(err, sql.ErrNoRows), 410, "消息已更新，请重新打开会话")
			ensure(err == nil, 503, "消息暂不可用")
		}
		rows, err = queryRows(s.conn, "SELECT payload FROM ("+historyQuery+") ORDER BY seq DESC", id, product, peer, end)
	case "threads":
		rows, err = queryRows(s.conn, threadsQuery, id)
	default:
		rows, err = queryRows(s.conn, "SELECT payload FROM market_messages WHERE sender=?1 OR recipient=?1 ORDER BY seq", id)
	}
	ensure(err == nil, 503, "消息暂不可用")
	for i, m := range rows {
		rows[i] = messageView(m, u)
	}
	if view != "chat" {
		return rows
	}
	cursor := ""
	if len(rows) > 30 {
		rows = rows[:30]
		cursor = str(rows[29]["id"])
	}
	slices.Reverse(rows)
	return Row{"items": rows, "before": cursor}
}
