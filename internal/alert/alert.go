package alert

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Telegram struct {
	Token  string
	ChatID string
}

type Sender struct {
	Telegram Telegram
	Webhooks []string
	client   *http.Client
}

func New(t Telegram, webhooks []string) *Sender {
	return &Sender{Telegram: t, Webhooks: webhooks, client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Sender) Send(endpoint, status, message string) {
	text := fmt.Sprintf("🔴 *%s* — %s\n%s", endpoint, status, message)
	if s.Telegram.Token != "" && s.Telegram.ChatID != "" {
		s.sendTelegram(text)
	}
	for _, wh := range s.Webhooks {
		s.sendWebhook(wh, text)
	}
}

func (s *Sender) sendTelegram(text string) {
	api := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", s.Telegram.Token)
	data := url.Values{
		"chat_id":    {s.Telegram.ChatID},
		"text":       {text},
		"parse_mode": {"Markdown"},
	}
	s.client.Post(api, "application/x-www-form-urlencoded", strings.NewReader(data.Encode()))
}

func (s *Sender) sendWebhook(whURL, text string) {
	payload := fmt.Sprintf(`{"text":%q}`, text)
	s.client.Post(whURL, "application/json", bytes.NewBufferString(payload))
}

// PingURL does a simple GET, returns (latencyMs, error).
func PingURL(rawURL string, timeoutSec int) (int, error) {
	c := &http.Client{Timeout: time.Duration(timeoutSec) * time.Second}
	start := time.Now()
	resp, err := c.Get(rawURL)
	lat := int(time.Since(start).Milliseconds())
	if err != nil {
		return lat, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 {
		return lat, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return lat, nil
}

// PingTCP connects to host:port.
func PingTCP(target string, timeoutSec int) (int, error) {
	start := time.Now()
	conn, err := net.DialTimeout("tcp", target, time.Duration(timeoutSec)*time.Second)
	lat := int(time.Since(start).Milliseconds())
	if err != nil {
		return lat, fmt.Errorf("TCP connect failed: %w", err)
	}
	conn.Close()
	return lat, nil
}

// PingDNS resolves the target using a simple DNS lookup.
func PingDNS(target string, timeoutSec int) (int, error) {
	start := time.Now()
	addrs, err := net.LookupHost(target)
	lat := int(time.Since(start).Milliseconds())
	if err != nil {
		return lat, fmt.Errorf("DNS lookup failed: %w", err)
	}
	if len(addrs) == 0 {
		return lat, fmt.Errorf("DNS lookup returned no addresses")
	}
	return lat, nil
}
