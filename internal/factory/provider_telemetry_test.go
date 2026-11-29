package factory

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mitkox/esf/internal/sandbox"
)

// With ESF_OTEL_FILE set, NewRuntime must hand out the traced
// provider: spans for operations through Runtime.Provider land in
// the telemetry file. Regression test for the unwired WrapProvider
// (fork issue #20): WrapProvider had no production call site, so
// ESF_OTEL_FILE sandbox telemetry stayed inert even though the
// decorator and its tests existed.
func TestNewRuntimeWiresSandboxTelemetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spans.jsonl")
	t.Setenv("ESF_OTEL_FILE", path)

	cfg := loadConfigBody(t, legacyCubeTOML)
	fake := sandbox.NewFake()
	runtime, err := NewRuntime(context.Background(), RuntimeOptions{Config: cfg, SandboxProvider: fake})
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	if runtime.Provider == sandbox.Provider(fake) {
		t.Fatal("Runtime.Provider is the bare injected provider with ESF_OTEL_FILE set; WrapProvider is not wired into the runtime")
	}
	if err := runtime.Provider.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read telemetry file: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var rec struct {
			Attributes map[string]any `json:"attributes"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("unmarshal telemetry record %q: %v", line, err)
		}
		if rec.Attributes["operation"] == "ping" {
			return
		}
	}
	t.Fatalf("no ping span in telemetry file; records: %s", data)
}

// With ESF_OTEL_FILE unset, the wiring is a no-op: NewRuntime hands
// out the injected provider itself, exactly as before.
func TestNewRuntimeTelemetryDisabledLeavesProviderBare(t *testing.T) {
	t.Setenv("ESF_OTEL_FILE", "")

	cfg := loadConfigBody(t, legacyCubeTOML)
	fake := sandbox.NewFake()
	runtime, err := NewRuntime(context.Background(), RuntimeOptions{Config: cfg, SandboxProvider: fake})
	if err != nil {
		t.Fatalf("NewRuntime: %v", err)
	}
	if runtime.Provider != sandbox.Provider(fake) {
		t.Fatalf("Runtime.Provider = %v, want the bare injected provider with telemetry disabled", runtime.Provider)
	}
}
