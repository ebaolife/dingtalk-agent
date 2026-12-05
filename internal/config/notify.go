package config

import (
	"fmt"
	"strings"
	"time"
)

// NotifyConfig controls desktop notifications for new messages and the
// daily reminder of overdue todos.
type NotifyConfig struct {
	Enabled bool `json:"enabled"` // new-message notifications
	// Which new messages notify (in conversations still unread in DingTalk):
	AtMe     bool     `json:"at_me"`     // messages that @ me
	AtAll    bool     `json:"at_all"`    // messages that @ everyone
	Direct   bool     `json:"direct"`    // single chats with people (not bots or apps)
	People   []string `json:"people"`    // messages from these people, anywhere
	Keywords []string `json:"keywords"`  // messages containing one of these words
	Todo     bool     `json:"todo"`      // daily reminder of overdue / due-today todos
	TodoTime string   `json:"todo_time"` // "HH:MM", local time
}

// DefaultNotifyConfig notifies @我 and single chats, and reminds of due
// todos at 09:30.
func DefaultNotifyConfig() NotifyConfig {
	return NotifyConfig{Enabled: true, AtMe: true, Direct: true, Todo: true, TodoTime: "09:30"}
}

// Normalize trims and dedupes the lists and validates TodoTime.
func (n NotifyConfig) Normalize() (NotifyConfig, error) {
	n.People = cleanList(n.People, 50)
	n.Keywords = cleanList(n.Keywords, 50)
	if n.TodoTime == "" {
		n.TodoTime = DefaultNotifyConfig().TodoTime
	}
	if _, err := time.Parse("15:04", n.TodoTime); err != nil {
		return n, fmt.Errorf("待办提醒时间格式应为 HH:MM，例如 09:30")
	}
	return n, nil
}

func cleanList(in []string, max int) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		k := strings.ToLower(s)
		if s == "" || seen[k] || len(out) >= max {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
}

// Notify returns the notification settings.
func (c *Config) Notify() NotifyConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	n := c.notify
	n.People = append([]string(nil), n.People...)
	n.Keywords = append([]string(nil), n.Keywords...)
	return n
}

// SetNotify validates, stores and persists the notification settings.
func (c *Config) SetNotify(n NotifyConfig) (NotifyConfig, error) {
	n, err := n.Normalize()
	if err != nil {
		return n, err
	}
	c.mu.Lock()
	c.notify, c.notifyChanged = n, true
	c.mu.Unlock()
	return n, c.save()
}
