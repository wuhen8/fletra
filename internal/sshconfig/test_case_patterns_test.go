package sshconfig

import "testing"

func TestHostPatternsAreCaseInsensitive(t *testing.T) {
	if !sshBlockMatches([]string{"Web-*"}, "WEB-prod") {
		t.Fatal("Host patterns must match aliases case-insensitively")
	}
	if sshBlockMatches([]string{"Web-*", "!WEB-prod"}, "web-prod") {
		t.Fatal("negated Host pattern must also be case-insensitive")
	}
}
