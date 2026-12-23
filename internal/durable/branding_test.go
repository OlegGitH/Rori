package durable

import (
	"strings"
	"testing"
)

func TestRoriIdentityPreservesDurableContracts(t *testing.T) {
	config := DefaultConfig("test-model")
	if !strings.HasPrefix(config.Executive, "You are Rori,") {
		t.Fatal("new runs must receive the Rori executive identity")
	}
	if config.PromptVersion != "rori-v0.2.2-alien-v1" {
		t.Fatalf("unexpected prompt version %q", config.PromptVersion)
	}
	if WorkflowName != "JarvisRunV1" || WorkflowNameV2 != "JarvisRunV2" || WorkflowNameV3 != "JarvisRunV3" || TaskQueue != "jarvis-v1" {
		t.Fatal("a display-name change must not strand existing workflows or workers")
	}
	if config.ManagerRounds != 8 || config.MaxJobs != 12 || config.MaxTools != 16 || config.MaxAttempts != 3 {
		t.Fatal("a display-name change must preserve execution budgets")
	}
}
