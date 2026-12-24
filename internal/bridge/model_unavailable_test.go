package bridge

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/skrashevich/quasar-bridge/internal/llm"
)

func quotaError() error {
	return &llm.UnavailableError{Err: errors.New("LLM returned HTTP 429"), RateLimited: true}
}

func homeModelEngine(t *testing.T, home homeFunc, model completionFunc) *Engine {
	t.Helper()
	e := &Engine{Home: home, LLM: model}
	cfg := DefaultRoutingConfig()
	cfg.Rules = []RoutingRule{{Name: "home", Route: "home", Match: RoutingMatch{ContainsAny: []string{"свет"}}}}
	if err := e.SetRouting(cfg); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestHomeCommandGoesToCloudWhileModelIsUnavailable(t *testing.T) {
	quota, homeCalls, probes := true, 0, 0
	e := homeModelEngine(t, func(context.Context, string) (string, error) {
		homeCalls++
		if quota {
			return "", quotaError()
		}
		return "Готово.", nil
	}, func(context.Context, []llm.Message, bool) (string, error) {
		probes++
		if quota {
			return "", quotaError()
		}
		return "Связь", nil
	})
	for i, want := range []struct {
		quota             bool
		route             string
		homeCalls, probes int
	}{
		{true, "yandex", 1, 0}, // The first failure is discovered by the command itself.
		{true, "yandex", 1, 1}, // Later commands do not wait for the inventory.
		{false, "home", 2, 2},  // Recovery is noticed by the next command.
		{false, "home", 3, 2},  // A healthy model is not probed.
	} {
		quota = want.quota
		result, err := e.Resolve(t.Context(), "выключи свет")
		if err != nil || result.Route != want.route || homeCalls != want.homeCalls || probes != want.probes {
			t.Fatalf("step %d: %+v err=%v home=%d probes=%d", i, result, err, homeCalls, probes)
		}
	}
}

func TestOtherHomeFailuresNeverReachCloud(t *testing.T) {
	failure := errors.New("home action failed; no cloud retry")
	e := homeModelEngine(t, func(context.Context, string) (string, error) { return "", failure },
		func(context.Context, []llm.Message, bool) (string, error) { return "Связь", nil })
	if result, err := e.Resolve(t.Context(), "выключи свет"); result.Route != "home" || !errors.Is(err, failure) {
		t.Fatalf("%+v err=%v", result, err)
	}
}

func TestReplyToHomeQuestionNeverReachesCloud(t *testing.T) {
	quota := false
	e := homeModelEngine(t, func(context.Context, string) (string, error) {
		if quota {
			return "", quotaError()
		}
		return "Включить свет только в спальне?", nil
	}, func(context.Context, []llm.Message, bool) (string, error) { return "", quotaError() })
	if _, err := e.Resolve(t.Context(), "включи свет"); err != nil {
		t.Fatal(err)
	}
	e.RecordDelivered(t.Context(), "включи свет", "Включить свет только в спальне?", true, false)
	quota = true
	decision := e.Decide(t.Context(), "да")
	if decision.Source != "dialogue" {
		t.Fatalf("fixture did not reach the pending question: %+v", decision)
	}
	result, err := e.ResolveDecision(t.Context(), "да", decision)
	if result.Route != "home" || cloudCanTakeOver(decision, result, err) {
		t.Fatalf("confirmation was sent to the cloud: %+v err=%v", result, err)
	}
}

func TestNativeSwitchesToCloudOnlyBeforeLocalProgress(t *testing.T) {
	for _, started := range []bool{false, true} {
		t.Run(map[bool]string{false: "before", true: "after"}[started], func(t *testing.T) {
			release := make(chan struct{})
			e := homeModelEngine(t, func(ctx context.Context, _ string) (string, error) {
				select {
				case <-release:
				case <-ctx.Done():
				}
				return "", quotaError()
			}, nil)
			n, up, down := soundSession(t, e)
			n.ProgressAfter = time.Hour
			if started {
				n.ProgressAfter = time.Millisecond
			}
			if err := n.Client(t.Context(), websocket.MessageBinary, airPlayListeningInput("quota", "выключи свет")); err != nil {
				t.Fatal(err)
			}
			if !started {
				close(release)
				if nextSoundFrame(t, up).Client.GetEvent().GetTextInput() == nil {
					t.Fatal("the original command was not sent to the cloud")
				}
				return
			}
			airPlayListeningResponse(t, down) // Local progress is audible.
			close(release)
			for {
				event := nextSoundFrame(t, up).Client.GetEvent()
				if event.GetTextInput() != nil {
					t.Fatal("two executors received the command")
				}
				if event.GetTtsGenerate() != nil {
					feedSpeech(t, n, event.GetHeader().GetMessageId(), 72, false)
					break
				}
			}
			for {
				part := nextSoundFrame(t, down).Server.GetEvent().GetDeferredAliceResponse()
				if part.GetIsLast() {
					if got := part.GetBaseResponse().GetText(); got != "Нейросеть сейчас недоступна: исчерпан лимит запросов. Команда не выполнена." {
						t.Fatalf("answer=%q", got)
					}
					return
				}
			}
		})
	}
}

func TestHomeModelClassifiesAndMainModelAnswers(t *testing.T) {
	var used []string
	model := func(name string) completionFunc {
		return func(_ context.Context, _ []llm.Message, structured bool) (string, error) {
			used = append(used, name)
			if structured {
				return `{"route":"llm"}`, nil
			}
			return "Ответ", nil
		}
	}
	e := &Engine{LLM: model("main"), HomeLLM: model("home")}
	cfg := DefaultRoutingConfig()
	cfg.Rules = nil
	if err := e.SetRouting(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Resolve(t.Context(), "почему небо голубое"); err != nil {
		t.Fatal(err)
	}
	if len(used) != 2 || used[0] != "home" || used[1] != "main" {
		t.Fatalf("models=%v", used)
	}
}
