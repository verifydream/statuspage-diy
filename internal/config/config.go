package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Monitor struct {
	Name      string `yaml:"name"`
	Type      string `yaml:"type"` // http | tcp | dns
	URL       string `yaml:"url"`
	Target    string `yaml:"target"`
	Query     string `yaml:"query"`
	Interval  int    `yaml:"interval"`  // seconds
	Threshold int    `yaml:"threshold"` // consecutive failures to open incident
	Timeout   int    `yaml:"timeout"`   // seconds
}

type Telegram struct {
	Token  string `yaml:"token"`
	ChatID string `yaml:"chat_id"`
}

type Config struct {
	Title      string    `yaml:"title"`
	RefreshSec int       `yaml:"refresh_sec"`
	Monitors   []Monitor `yaml:"monitors"`
	Telegram   Telegram  `yaml:"telegram"`
	Webhooks   []string  `yaml:"webhooks"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Title == "" {
		c.Title = "Status Page"
	}
	if c.RefreshSec <= 0 {
		c.RefreshSec = 30
	}
	for i := range c.Monitors {
		m := &c.Monitors[i]
		if m.Interval <= 0 {
			m.Interval = 60
		}
		if m.Threshold <= 0 {
			m.Threshold = 3
		}
		if m.Timeout <= 0 {
			m.Timeout = 10
		}
		switch m.Type {
		case "http":
			if m.URL == "" {
				return nil, fmt.Errorf("monitor %q: http requires url", m.Name)
			}
		case "tcp", "dns":
			if m.Target == "" {
				return nil, fmt.Errorf("monitor %q: %s requires target", m.Name, m.Type)
			}
		default:
			return nil, fmt.Errorf("monitor %q: unknown type %q", m.Name, m.Type)
		}
	}
	return &c, nil
}
