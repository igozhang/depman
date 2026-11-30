package deploy

import (
	"testing"
	"time"
)

func TestDefaultRemotePath(t *testing.T) {
	got := defaultRemotePath(time.Date(2026, 11, 30, 10, 7, 0, 0, time.Local))
	if got != "/tmp/depman-202611301007" {
		t.Fatalf("got %s", got)
	}
}
