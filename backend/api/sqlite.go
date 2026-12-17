package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed schema.sql
var schema string

const (
	collectionFormat = "collections-v2"
	rowFormat        = "rows-v3"
)

var errStaleRevision = errors.New("数据库已被其他实例修改")

type sqliteStore struct {
	conn *sql.DB
	rev  int
	rows bool
}

func openSQLite(file string, data Data) (*sqliteStore, error) {
	path, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}

	// 单实例串行写，复用连接，使用参数绑定代替拼接 SQL 和启动外部进程。
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_busy_timeout=5000&_synchronous=FULL&_txlock=immediate"}
	conn, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	s := &sqliteStore{conn: conn}
	if err = s.load(data); err != nil {
		conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *sqliteStore) load(data Data) error {
	tx, err := s.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE IF NOT EXISTS state(id INTEGER PRIMARY KEY CHECK(id=1), rev INTEGER NOT NULL, payload TEXT NOT NULL);
		INSERT OR IGNORE INTO state VALUES(1,0,'{}');
		CREATE TABLE IF NOT EXISTS collections(name TEXT PRIMARY KEY,payload TEXT NOT NULL);`)
	if err != nil {
		return err
	}
	var format string
	if err = tx.QueryRow("SELECT rev,payload FROM state WHERE id=1").Scan(&s.rev, &format); err != nil {
		return err
	}
	s.rows = format == rowFormat
	if !s.rows && format != collectionFormat {
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM collections").Scan(&count); err != nil {
			return err
		}
		if count != 0 || json.Unmarshal([]byte(format), &data) != nil || data == nil {
			return errors.New("旧版快照异常")
		}
	} else {
		if err = loadCollections(tx, data, s.rows); err != nil {
			return err
		}
		if s.rows {
			// 商品以最新发布在前，订单以创建顺序加载。历史消息仅在打开会话时读取。
			data["products"], err = queryRows(tx, "SELECT payload FROM market_products ORDER BY seq DESC")
			if err != nil {
				return err
			}
			data["orders"], err = queryRows(tx, "SELECT payload FROM market_orders ORDER BY seq")
			if err != nil {
				return err
			}
			delete(data, "messages")
		}
	}
	return tx.Commit()
}

func loadCollections(tx *sql.Tx, data Data, split bool) error {
	rows, err := tx.Query("SELECT name,payload FROM collections")
	if err != nil {
		return err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var name string
		var raw []byte
		if err = rows.Scan(&name, &raw); err != nil {
			return err
		}
		if split && rowTable(name) != "" {
			return errors.New("存在重复的数据来源")
		}
		var items Rows
		if err = json.Unmarshal(raw, &items); err != nil {
			return err
		}
		data[name] = items
		found[name] = true
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for name := range data {
		if !found[name] && !(split && rowTable(name) != "") {
			return fmt.Errorf("缺少集合 %s", name)
		}
	}
	return nil
}

type rowReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

func queryRows(db rowReader, query string, args ...any) (Rows, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := Rows{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var row Row
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		items = append(items, row)
	}
	return items, rows.Err()
}

// 表名只来自此固定映射。其他低频集合仍保留原 JSON 格式。
func rowTable(name string) string {
	switch name {
	case "products":
		return "market_products"
	case "orders":
		return "market_orders"
	case "messages":
		return "market_messages"
	}
	return ""
}

func writeRows(tx *sql.Tx, name string, items Rows, replace bool) error {
	table := rowTable(name)
	if table == "" {
		return fmt.Errorf("未知行表 %s", name)
	}
	if replace {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return err
		}
	}
	if len(items) == 0 {
		return nil
	}
	stmt := "INSERT INTO " + table + "(id,payload) VALUES(?,?)"
	// 全量迁移时禁止覆盖重复 ID。消息只允许新增。
	if !replace && name != "messages" {
		stmt += " ON CONFLICT(id) DO UPDATE SET payload=excluded.payload"
	}
	insert, err := tx.Prepare(stmt)
	if err != nil {
		return err
	}
	defer insert.Close()
	for i := range items {
		if name == "products" {
			i = len(items) - 1 - i
		}
		row := items[i]
		if name == "messages" && replace && str(row["id"]) == "" {
			// 兼容没有消息编号的早期体验快照，为后续翻页生成稳定编号。
			row = copyRow(row)
			row["id"] = token(16)
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if _, err = insert.Exec(str(row["id"]), string(raw)); err != nil {
			return err
		}
	}
	return nil
}

func replaceCollection(tx *sql.Tx, data Data, name string) error {
	items, ok := data[name]
	if !ok {
		return fmt.Errorf("未知集合 %s", name)
	}
	if rowTable(name) != "" {
		return writeRows(tx, name, items, true)
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT OR REPLACE INTO collections(name,payload) VALUES(?,?)", name, string(raw))
	return err
}

// 首次写入同时迁移旧数据。版本校验、订单与库存更新、移除旧副本全部在同一事务内完成。
func (s *sqliteStore) commit(data Data, delta writeSet) error {
	tx, err := s.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE state SET rev=rev+1,payload=? WHERE id=1 AND rev=?", rowFormat, s.rev)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errStaleRevision
	}
	if !s.rows {
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		for name := range data {
			if err = replaceCollection(tx, data, name); err != nil {
				return err
			}
		}
		if _, err = tx.Exec("DELETE FROM collections WHERE name IN ('products','orders','messages')"); err != nil {
			return err
		}
	} else {
		for _, name := range delta.replace {
			if err = replaceCollection(tx, data, name); err != nil {
				return err
			}
		}
		if err = writeRows(tx, "orders", delta.orders, false); err != nil {
			return err
		}
		if err = writeRows(tx, "products", delta.products, false); err != nil {
			return err
		}
		if err = writeRows(tx, "messages", delta.messages, false); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.rev++
	s.rows = true
	return nil
}
