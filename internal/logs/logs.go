// Package logs reads buildkite-agent log output.
package logs

import "strings"

const startBanner = "Starting buildkite-agent v"

// SinceStart returns the log from the agent's most recent start onwards, so an
// earlier run's lines can't satisfy a check.
func SinceStart(text string) string {
	if i := strings.LastIndex(text, startBanner); i >= 0 {
		return text[i:]
	}
	return text
}

// Registered reports whether the log shows a successful registration.
func Registered(text string) bool {
	return strings.Contains(text, "Successfully registered agent")
}
