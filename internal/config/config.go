// Package config renders buildkite-agent.cfg.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

type Agent struct {
	Token       string
	Name        string
	Tags        []string
	Spawn       int
	BuildPath   string
	HooksPath   string
	PluginsPath string
}

// Tags returns queue=<queue> followed by the comma-separated extra tags.
func Tags(queue, extra string) ([]string, error) {
	if queue == "" {
		return nil, errors.New("queue is required")
	}
	tags := []string{"queue=" + queue}
	for _, t := range strings.Split(extra, ",") {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		k, _, ok := strings.Cut(t, "=")
		if !ok || k == "" {
			return nil, fmt.Errorf("tag %q: want key=value", t)
		}
		if k == "queue" {
			return nil, errors.New("set the queue with --queue, not --tags")
		}
		tags = append(tags, t)
	}
	return tags, nil
}

func Render(a Agent) ([]byte, error) {
	if a.Token == "" {
		return nil, errors.New("token is empty")
	}
	if a.Spawn < 1 {
		return nil, errors.New("spawn must be at least 1")
	}
	values := []struct{ key, val string }{
		{"token", a.Token},
		{"name", a.Name},
		{"tags", strings.Join(a.Tags, ",")},
		{"build-path", a.BuildPath},
		{"hooks-path", a.HooksPath},
		{"plugins-path", a.PluginsPath},
	}
	// The agent's parser strips ' and " from the ends, turns a literal \n into a
	// newline and doesn't unescape anything else, so values are written raw.
	for _, v := range values {
		if strings.ContainsAny(v.val, "\"'\n\r") || strings.Contains(v.val, `\n`) {
			return nil, fmt.Errorf("%s contains a quote, newline or \\n: %s", v.key, v.val)
		}
	}

	var b bytes.Buffer
	b.WriteString("# Managed by bksetup. Changes are overwritten on the next install.\n")
	for i, v := range values {
		fmt.Fprintf(&b, "%s=\"%s\"\n", v.key, v.val)
		if i == 2 {
			fmt.Fprintf(&b, "spawn=%d\n", a.Spawn)
		}
	}
	return b.Bytes(), nil
}
