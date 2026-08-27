// Package store 提供基于 SQLite（modernc.org/sqlite，纯 Go 驱动）的
// 持久化实现。所有表在 Open 时通过迁移建表，保证服务重启后结构一致。
package store

import (
	"database/sql"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

// SchemaVersion 是当前库结构的版本号，未来变更结构时递增并追加迁移。
const SchemaVersion = 1

// DB 封装 SQLite 连接池并提供并发安全的打开/关闭。
type DB struct {
	sql *sql.DB
	mu  sync.Mutex
}

// Open 打开（或创建）SQLite 数据库并执行建表迁移。
// 启用 WAL 日志模式与外键约束；单写者场景下 WAL 同时允许
// 并行读，支持条带批量导入与谱系查询并发执行。
func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	db := &DB{sql: sqlDB}
	if err := db.migrate(); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return db, nil
}

// Close 关闭数据库连接。
func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sql == nil {
		return nil
	}
	err := d.sql.Close()
	d.sql = nil
	return err
}

// SQL 返回底层连接供各 Store 使用。
func (d *DB) SQL() *sql.DB {
	return d.sql
}

// migrate 执行建表迁移。全部使用 IF NOT EXISTS，保证幂等：
// 服务重启、--smoke-test 重复打开同一库都不会报错。
func (d *DB) migrate() error {
	const ddl = `
CREATE TABLE IF NOT EXISTS schema_meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS product_batches (
	id         TEXT PRIMARY KEY,
	code       TEXT NOT NULL UNIQUE,
	sensor     TEXT NOT NULL,
	region     TEXT NOT NULL,
	min_lon    REAL NOT NULL,
	max_lon    REAL NOT NULL,
	min_lat    REAL NOT NULL,
	max_lat    REAL NOT NULL,
	start_time INTEGER NOT NULL,
	end_time   INTEGER NOT NULL,
	crs        TEXT NOT NULL,
	status     TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	sealed_at  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS image_strips (
	id            TEXT PRIMARY KEY,
	batch_id      TEXT NOT NULL REFERENCES product_batches(id),
	strip_code    TEXT NOT NULL,
	sensor        TEXT NOT NULL,
	orbit_no      INTEGER NOT NULL,
	min_lon       REAL NOT NULL,
	max_lon       REAL NOT NULL,
	min_lat       REAL NOT NULL,
	max_lat       REAL NOT NULL,
	acquired_at   INTEGER NOT NULL,
	crs           TEXT NOT NULL,
	cloud_cover_pct REAL NOT NULL,
	status        TEXT NOT NULL,
	created_at    INTEGER NOT NULL,
	UNIQUE (batch_id, strip_code)
);
CREATE INDEX IF NOT EXISTS idx_strips_batch ON image_strips(batch_id);

CREATE TABLE IF NOT EXISTS atmos_parameters (
	id              TEXT PRIMARY KEY,
	param_code      TEXT NOT NULL,
	param_type      TEXT NOT NULL,
	source_product  TEXT NOT NULL,
	version         TEXT NOT NULL,
	valid_from      INTEGER NOT NULL,
	valid_to        INTEGER NOT NULL,
	min_lon         REAL NOT NULL,
	max_lon         REAL NOT NULL,
	min_lat         REAL NOT NULL,
	max_lat         REAL NOT NULL,
	crs             TEXT NOT NULL,
	aod_value       REAL NOT NULL,
	aod_uncertainty REAL NOT NULL,
	wv_value        REAL NOT NULL,
	wv_uncertainty  REAL NOT NULL,
	status          TEXT NOT NULL,
	note            TEXT NOT NULL DEFAULT '',
	created_at      INTEGER NOT NULL,
	excluded_at     INTEGER NOT NULL DEFAULT 0,
	UNIQUE (param_code, version)
);
CREATE INDEX IF NOT EXISTS idx_params_status ON atmos_parameters(status);

CREATE TABLE IF NOT EXISTS lineage_edges (
	id           TEXT PRIMARY KEY,
	strip_id     TEXT NOT NULL REFERENCES image_strips(id),
	param_id     TEXT NOT NULL REFERENCES atmos_parameters(id),
	match_kind   TEXT NOT NULL,
	match_score  REAL NOT NULL,
	status       TEXT NOT NULL,
	created_at   INTEGER NOT NULL,
	confirmed_at INTEGER NOT NULL DEFAULT 0,
	replaced_by  TEXT NOT NULL DEFAULT '',
	UNIQUE (strip_id, param_id)
);
CREATE INDEX IF NOT EXISTS idx_edges_strip ON lineage_edges(strip_id);

CREATE TABLE IF NOT EXISTS uncertainty_items (
	id                 TEXT PRIMARY KEY,
	strip_id           TEXT NOT NULL REFERENCES image_strips(id),
	edge_id            TEXT NOT NULL REFERENCES lineage_edges(id),
	param_type         TEXT NOT NULL,
	sensitivity        REAL NOT NULL,
	param_uncertainty  REAL NOT NULL,
	contribution       REAL NOT NULL,
	created_at         INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_unc_strip ON uncertainty_items(strip_id);
CREATE INDEX IF NOT EXISTS idx_unc_edge ON uncertainty_items(edge_id);

CREATE TABLE IF NOT EXISTS lineage_snapshots (
	id            TEXT PRIMARY KEY,
	batch_id      TEXT NOT NULL REFERENCES product_batches(id),
	version       INTEGER NOT NULL,
	label         TEXT NOT NULL,
	status        TEXT NOT NULL,
	created_at    INTEGER NOT NULL,
	published_at  INTEGER NOT NULL DEFAULT 0,
	superseded_by TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS snapshot_edges (
	snapshot_id   TEXT NOT NULL REFERENCES lineage_snapshots(id),
	edge_id       TEXT NOT NULL,
	strip_code    TEXT NOT NULL,
	param_code    TEXT NOT NULL,
	param_type    TEXT NOT NULL,
	param_version TEXT NOT NULL,
	edge_status   TEXT NOT NULL,
	match_score   REAL NOT NULL,
	PRIMARY KEY (snapshot_id, edge_id)
);
`
	if _, err := d.sql.Exec(ddl); err != nil {
		return fmt.Errorf("exec schema: %w", err)
	}
	_, err := d.sql.Exec(`INSERT OR REPLACE INTO schema_meta(key, value) VALUES ('schema_version', ?)`, fmt.Sprintf("%d", SchemaVersion))
	return err
}

// NowMillis 返回当前 Unix 毫秒时间戳，统一由 store 层注入
// 以便测试替换。
func NowMillis() int64 {
	return timeNow()
}
