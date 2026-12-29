package server

import (
	"testing"
	"time"

	"github.com/sirupsen/logrus"
)

func TestWithWriteTimeout(t *testing.T) {
	if got := New(logrus.New()).httpServer().WriteTimeout; got != 15*time.Second {
		t.Fatalf("default WriteTimeout = %s, want 15s", got)
	}
	if got := New(logrus.New()).WithWriteTimeout(60 * time.Second).httpServer().WriteTimeout; got != 60*time.Second {
		t.Fatalf("WriteTimeout = %s, want 60s", got)
	}
}
