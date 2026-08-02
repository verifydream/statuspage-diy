package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	id, err := db.UpsertEndpoint(Endpoint{Name: "web", Type: "http", Target: "https://example.com", Interval: 60, Threshold: 3, Timeout: 10, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	// upsert same name returns same id
	id2, err := db.UpsertEndpoint(Endpoint{Name: "web", Type: "http", Target: "https://example.com", Interval: 60, Threshold: 3, Timeout: 10, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if id != id2 {
		t.Fatalf("upsert created duplicate: %d vs %d", id, id2)
	}

	// record failures -> incident opens at threshold
	opened, failures, err := db.RecordFailure(id, 0, 3)
	if err != nil || opened || failures != 1 {
		t.Fatalf("failure 1: opened=%v failures=%d err=%v", opened, failures, err)
	}
	opened, failures, err = db.RecordFailure(id, 1, 3)
	if err != nil || opened || failures != 2 {
		t.Fatalf("failure 2: opened=%v failures=%d err=%v", opened, failures, err)
	}
	opened, _, err = db.RecordFailure(id, 2, 3)
	if err != nil || !opened {
		t.Fatalf("failure 3 should open incident: opened=%v err=%v", opened, err)
	}
	has, err := db.HasOpenIncident(id)
	if err != nil || !has {
		t.Fatalf("expected open incident, got has=%v err=%v", has, err)
	}
	// no duplicate open
	opened, _, err = db.RecordFailure(id, 3, 3)
	if err != nil || opened {
		t.Fatalf("second open should be suppressed: opened=%v err=%v", opened, err)
	}
	// recovery closes
	if err := db.CloseIncident(id); err != nil {
		t.Fatal(err)
	}
	has, _ = db.HasOpenIncident(id)
	if has {
		t.Fatal("incident should be closed")
	}

	// checks + aggregate
	now := time.Now()
	for i := 0; i < 9; i++ {
		if err := db.InsertCheck(Check{EndpointID: id, Status: "up", LatencyMS: 100, CheckedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.InsertCheck(Check{EndpointID: id, Status: "down", LatencyMS: 0, CheckedAt: now}); err != nil {
		t.Fatal(err)
	}
	uptime, avgLat, total, err := db.Aggregate(id, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if total != 10 || uptime != 90.0 || avgLat != 90.0 {
		t.Fatalf("aggregate wrong: uptime=%v avg=%v total=%d", uptime, avgLat, total)
	}

	incs, err := db.IncidentHistory(id, 10)
	if err != nil || len(incs) != 1 {
		t.Fatalf("incident history: n=%d err=%v", len(incs), err)
	}
	if incs[0].Status != "closed" || !incs[0].ClosedAt.Valid {
		t.Fatalf("incident should be closed with timestamp: %+v", incs[0])
	}
}
