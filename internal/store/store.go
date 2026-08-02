package store

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

type Endpoint struct {
	ID         int64
	Name       string
	Type       string
	Target     string
	Interval   int
	Threshold  int
	Timeout    int
	CreatedAt  time.Time
}

type Check struct {
	ID         int64
	EndpointID int64
	Status     string // up | down
	LatencyMS  int
	Error      string
	CheckedAt  time.Time
}

type Incident struct {
	ID         int64
	EndpointID int64
	Status     string // open | closed
	OpenedAt   time.Time
	ClosedAt   sql.NullTime
	Failures   int
}

type DB struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS endpoints (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	type TEXT NOT NULL,
	target TEXT NOT NULL,
	interval_sec INTEGER NOT NULL DEFAULT 60,
	threshold INTEGER NOT NULL DEFAULT 3,
	timeout_sec INTEGER NOT NULL DEFAULT 10,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS checks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	endpoint_id INTEGER NOT NULL,
	status TEXT NOT NULL,
	latency_ms INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	checked_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_checks_endpoint ON checks(endpoint_id, checked_at);
CREATE TABLE IF NOT EXISTS incidents (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	endpoint_id INTEGER NOT NULL,
	status TEXT NOT NULL DEFAULT 'open',
	opened_at TEXT NOT NULL,
	closed_at TEXT,
	failures INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_incidents_endpoint ON incidents(endpoint_id, status);
`

func Open(path string) (*DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=wal_mode(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &DB{db: db}, nil
}

func (d *DB) Close() error { return d.db.Close() }

func (d *DB) UpsertEndpoint(e Endpoint) (int64, error) {
	var id int64
	err := d.db.QueryRow(`SELECT id FROM endpoints WHERE name = ?`, e.Name).Scan(&id)
	if err == sql.ErrNoRows {
		res, err := d.db.Exec(`INSERT INTO endpoints(name, type, target, interval_sec, threshold, timeout_sec, created_at) VALUES(?,?,?,?,?,?,?)`,
			e.Name, e.Type, e.Target, e.Interval, e.Threshold, e.Timeout, e.CreatedAt.Format(time.RFC3339))
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
	if err != nil {
		return 0, err
	}
	_, err = d.db.Exec(`UPDATE endpoints SET type=?, target=?, interval_sec=?, threshold=?, timeout_sec=? WHERE id=?`,
		e.Type, e.Target, e.Interval, e.Threshold, e.Timeout, id)
	return id, err
}

func (d *DB) ListEndpoints() ([]Endpoint, error) {
	rows, err := d.db.Query(`SELECT id, name, type, target, interval_sec, threshold, timeout_sec, created_at FROM endpoints ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Endpoint
	for rows.Next() {
		var e Endpoint
		var ts string
		if err := rows.Scan(&e.ID, &e.Name, &e.Type, &e.Target, &e.Interval, &e.Threshold, &e.Timeout, &ts); err != nil {
			return nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339, ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (d *DB) InsertCheck(c Check) error {
	_, err := d.db.Exec(`INSERT INTO checks(endpoint_id, status, latency_ms, error, checked_at) VALUES(?,?,?,?,?)`,
		c.EndpointID, c.Status, c.LatencyMS, c.Error, c.CheckedAt.Format(time.RFC3339))
	return err
}

func (d *DB) OpenIncident(eid int64, failures int) (int64, error) {
	res, err := d.db.Exec(`INSERT INTO incidents(endpoint_id, status, opened_at, failures) VALUES(?, 'open', ?, ?)`,
		eid, time.Now().Format(time.RFC3339), failures)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) CloseIncident(eid int64) error {
	_, err := d.db.Exec(`UPDATE incidents SET status='closed', closed_at=? WHERE endpoint_id=? AND status='open'`,
		time.Now().Format(time.RFC3339), eid)
	return err
}

func (d *DB) HasOpenIncident(eid int64) (bool, error) {
	var n int
	err := d.db.QueryRow(`SELECT COUNT(*) FROM incidents WHERE endpoint_id=? AND status='open'`, eid).Scan(&n)
	return n > 0, err
}

func (d *DB) RecordFailure(eid int64, lastFailures int, threshold int) (incidentOpened bool, failures int, err error) {
	failures = lastFailures + 1
	if failures >= threshold {
		open, err := d.HasOpenIncident(eid)
		if err != nil {
			return false, failures, err
		}
		if !open {
			if _, err := d.OpenIncident(eid, failures); err != nil {
				return false, failures, err
			}
			return true, failures, nil
		}
	}
	return false, failures, nil
}

// Aggregate returns (uptimePct, avgLatency, totalChecks) for the given range.
func (d *DB) Aggregate(eid int64, since time.Time) (float64, float64, int, error) {
	var total, up int
	var sumLat int64
	rows, err := d.db.Query(`SELECT status, latency_ms FROM checks WHERE endpoint_id=? AND checked_at >= ?`, eid, since.Format(time.RFC3339))
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var st string
		var lat int
		if err := rows.Scan(&st, &lat); err != nil {
			return 0, 0, 0, err
		}
		total++
		sumLat += int64(lat)
		if st == "up" {
			up++
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, 0, err
	}
	if total == 0 {
		return 100, 0, 0, nil
	}
	return float64(up) / float64(total) * 100, float64(sumLat) / float64(total), total, nil
}

func (d *DB) IncidentHistory(eid int64, limit int) ([]Incident, error) {
	rows, err := d.db.Query(`SELECT id, endpoint_id, status, opened_at, closed_at, failures FROM incidents WHERE endpoint_id=? ORDER BY opened_at DESC LIMIT ?`, eid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Incident
	for rows.Next() {
		var i Incident
		var opened string
		var closed sql.NullString
		if err := rows.Scan(&i.ID, &i.EndpointID, &i.Status, &opened, &closed, &i.Failures); err != nil {
			return nil, err
		}
		i.OpenedAt, _ = time.Parse(time.RFC3339, opened)
		if closed.Valid {
			t, _ := time.Parse(time.RFC3339, closed.String)
			i.ClosedAt = sql.NullTime{Time: t, Valid: true}
		}
		out = append(out, i)
	}
	return out, rows.Err()
}
