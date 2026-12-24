package bridge

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/skrashevich/quasar-bridge/internal/llm"
)

func TestModelReceivesCurrentLocalTime(t *testing.T) {
	var system string
	e := &Engine{
		Clock: func() time.Time {
			return time.Date(2026, time.March, 1, 22, 5, 0, 0, time.UTC).In(time.FixedZone("UTC+3", 3*60*60))
		},
		LLM: completionFunc(func(_ context.Context, messages []llm.Message, _ bool) (string, error) {
			system = messages[0].Content
			return "Понедельник.", nil
		}),
	}
	if _, err := e.Fallback(t.Context(), "какой сегодня день"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(system, "Сейчас понедельник, 2 марта 2026 года, 01:05 (UTC+3).") {
		t.Fatalf("system prompt has no local time: %q", system)
	}
}
