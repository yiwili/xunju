package main

import (
	"database/sql"
	"encoding/json"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

type dbRunner interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}
type Store struct {
	q   dbRunner
	db  *sql.DB
	rev *atomic.Int64
}

const schema = `PRAGMA journal_mode=WAL;
 PRAGMA busy_timeout=5000;
 PRAGMA secure_delete=ON;
 CREATE TABLE IF NOT EXISTS objects (
 bucket TEXT NOT NULL,key TEXT NOT NULL,body TEXT NOT NULL,updated INTEGER NOT NULL,PRIMARY KEY(bucket,key));
 CREATE INDEX IF NOT EXISTS recent ON objects(bucket,updated DESC);
 `

func NewStore(dir string) (*Store, error) {
	file := ":memory:"
	if dir != "" && dir != ":memory:" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		file = filepath.Join(dir, "xunju.sqlite")
	}
	db, err := sql.Open("sqlite", file)
	if err != nil {
		return nil, err
	}
	// One connection gives :memory: the same transaction semantics as a file,
	// and keeps every PRAGMA and queued read on the initialized connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err = db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{q: db, db: db, rev: &atomic.Int64{}}, nil
}
func (s *Store) Close() error { return s.db.Close() }

// Infrastructure failures unwind the current transaction. A failed disk
// write may never look like a missing permission or an accepted delivery.
func mustDB(err error) {
	if err != nil {
		panic(E(500, "本机数据库操作未完成，请检查磁盘和目录权限"))
	}
}
func (s *Store) Revision() int64 { return s.rev.Load() }
func (s *Store) Raw(bucket, id string) any {
	var src string
	err := s.q.QueryRow("SELECT body FROM objects WHERE bucket=? AND key=?", bucket, id).Scan(&src)
	if err == sql.ErrNoRows {
		return nil
	}
	mustDB(err)
	var v any
	mustDB(json.Unmarshal([]byte(src), &v))
	return v
}
func (s *Store) Get(bucket, id string) M { return Obj(s.Raw(bucket, id)) }
func (s *Store) exec(query string, args ...any) {
	result, e := s.q.Exec(query, args...)
	mustDB(e)
	if n, _ := result.RowsAffected(); n != 0 {
		s.rev.Add(1)
	}
}
func (s *Store) Put(bucket, id string, v any) {
	buf, e := json.Marshal(v)
	mustDB(e)
	s.exec(`INSERT INTO objects(bucket,key,body,updated) VALUES(?,?,?,?)
 ON CONFLICT(bucket,key) DO UPDATE SET body=excluded.body,updated=excluded.updated`, bucket, id, string(buf), Ms())
}
func (s *Store) Del(bucket, id string) {
	s.exec("DELETE FROM objects WHERE bucket=? AND key=?", bucket, id)
}
func (s *Store) Clear(bucket string) { s.exec("DELETE FROM objects WHERE bucket=?", bucket) }
func (s *Store) Expire(bucket string, before int64) {
	s.exec("DELETE FROM objects WHERE bucket=? AND updated<?", bucket, before)
}
func (s *Store) Trim(bucket string, n int) {
	s.exec(`DELETE FROM objects WHERE rowid IN (SELECT rowid FROM objects WHERE bucket=? ORDER BY updated DESC,rowid DESC LIMIT -1 OFFSET ?)`, bucket, max(n, 0))
}
func (s *Store) rows(query string, args ...any) []M {
	rows, err := s.q.Query(query, args...)
	mustDB(err)
	defer rows.Close()
	out := []M{}
	for rows.Next() {
		var body string
		mustDB(rows.Scan(&body))
		var v any
		mustDB(json.Unmarshal([]byte(body), &v))
		if m := Obj(v); m != nil {
			out = append(out, m)
		}
	}
	mustDB(rows.Err())
	return out
}
func (s *Store) All(bucket string, limit ...int) []M {
	n := 5000
	if len(limit) > 0 {
		n = limit[0]
	}
	return s.rows(`SELECT body FROM objects WHERE bucket=? ORDER BY updated DESC,rowid DESC LIMIT ?`, bucket, n)
}
func (s *Store) Atomic(work func(*Store) error) (err error) {
	if _, inTx := s.q.(*sql.Tx); inTx {
		return work(s)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return E(500, "无法开始本机事务")
	}
	defer tx.Rollback()
	sub := &Store{db: s.db, q: tx, rev: &atomic.Int64{}}
	if err = work(sub); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return E(500, "本机事务未完成")
	}
	if sub.Revision() > 0 {
		s.rev.Add(1)
	}
	return nil
}
func (s *Store) Note(scope, text string, level ...string) {
	severity := "info"
	if len(level) > 0 {
		severity = level[0]
	}
	id := ID()
	s.Put("logs", id, M{"id": id, "scope": scope, "text": Redact(text, 230), "time": Ms(), "level": severity})
	s.Trim("logs", 150)
}

type Vault struct {
	mu        sync.Mutex
	db        *Store
	transient map[string]string
}

func NewVault(s *Store) *Vault       { return &Vault{db: s, transient: make(map[string]string)} }
func (v *Vault) Saved(k string) bool { return S(v.db.Raw("secrets", k)) != "" }
func (v *Vault) Has(k string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.transient[k] != "" || v.Saved(k)
}
func (v *Vault) Get(k string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if s := v.transient[k]; s != "" {
		return s, nil
	}
	s := S(v.db.Raw("secrets", k))
	if s == "" {
		return "", nil
	}
	value, err := protectLocal(s, false)
	if err != nil {
		return "", E(400, "请用原 Windows 用户解锁凭据，或重新填写")
	}
	v.transient[k] = value
	return value, nil
}
func (v *Vault) Put(k, value string, remember bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if remember && value != "" {
		data, err := protectLocal(value, true)
		if err != nil {
			return E(400, "当前用户加密保存未完成，请取消记住后重试")
		}
		v.db.Put("secrets", k, data)
	} else {
		v.db.Del("secrets", k)
	}
	if value != "" {
		v.transient[k] = value
	} else {
		delete(v.transient, k)
	}
	return nil
}
