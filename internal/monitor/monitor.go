package monitor

import (
	"context"
	"log"
	"sync"
	"time"

	"statuspagediy/internal/alert"
	"statuspagediy/internal/config"
	"statuspagediy/internal/store"
)

type Engine struct {
	cfg    *config.Config
	db     *store.DB
	sender *alert.Sender

	mu        sync.Mutex
	failures  map[int64]int
	lastAlert map[int64]time.Time
}

func New(cfg *config.Config, db *store.DB, sender *alert.Sender) *Engine {
	return &Engine{
		cfg:       cfg,
		db:        db,
		sender:    sender,
		failures:  make(map[int64]int),
		lastAlert: make(map[int64]time.Time),
	}
}

func (e *Engine) Start(ctx context.Context) error {
	for _, m := range e.cfg.Monitors {
		eid, err := e.db.UpsertEndpoint(store.Endpoint{
			Name:      m.Name,
			Type:      m.Type,
			Target:    m.URL + m.Target,
			Interval:  m.Interval,
			Threshold: m.Threshold,
			Timeout:   m.Timeout,
			CreatedAt: time.Now(),
		})
		if err != nil {
			return err
		}
		go e.runMonitor(ctx, m, eid)
	}
	return nil
}

func (e *Engine) runMonitor(ctx context.Context, m config.Monitor, eid int64) {
	// check once immediately, then on ticker
	e.check(ctx, m, eid)
	t := time.NewTicker(time.Duration(m.Interval) * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.check(ctx, m, eid)
		}
	}
}

func (e *Engine) check(ctx context.Context, m config.Monitor, eid int64) {
	var lat int
	var err error
	switch m.Type {
	case "http":
		lat, err = alert.PingURL(m.URL, m.Timeout)
	case "tcp":
		lat, err = alert.PingTCP(m.Target, m.Timeout)
	case "dns":
		lat, err = alert.PingDNS(m.Target, m.Timeout)
	}

	status := "up"
	errStr := ""
	if err != nil {
		status = "down"
		errStr = err.Error()
	}
	if err := e.db.InsertCheck(store.Check{
		EndpointID: eid, Status: status, LatencyMS: lat, Error: errStr, CheckedAt: time.Now(),
	}); err != nil {
		log.Printf("check insert failed for %s: %v", m.Name, err)
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if status == "down" {
		e.failures[eid]++
		open, _ := e.db.HasOpenIncident(eid)
		if e.failures[eid] >= m.Threshold && !open {
			e.db.OpenIncident(eid, e.failures[eid])
			if time.Since(e.lastAlert[eid]) > 5*time.Minute {
				e.sender.Send(m.Name, "🔴 DOWN", errStr)
				e.lastAlert[eid] = time.Now()
			}
		}
		return
	}

	// up: recovery
	if e.failures[eid] > 0 {
		e.failures[eid] = 0
		e.db.CloseIncident(eid)
		if time.Since(e.lastAlert[eid]) > 5*time.Minute {
			e.sender.Send(m.Name, "🟢 recovered", "Endpoint is back up")
			e.lastAlert[eid] = time.Now()
		}
	}
}
