// Tests DockerDriver validation, runtime bounds, CLI orchestration, and proxying.
// Uses a deterministic stub `docker` binary in t.TempDir() so production code stays clean.
package sandbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testInternalToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// installFakeDocker writes a deterministic stub `docker` executable onto PATH.
func installFakeDocker(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "docker.log")
	binPath := filepath.Join(dir, "docker")
	body := "#!/usr/bin/env bash\nset -euo pipefail\nprintf '%s\\n' \"$*\" >> \"" + logPath + "\"\n" + script + "\n"
	if err := os.WriteFile(binPath, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

// inspectPayload returns Docker-compatible inspect JSON for a single sandbox container.
func inspectPayload(t *testing.T, accountID string, egress EgressMode, running bool, hostPort string, token string) string {
	t.Helper()
	entry := map[string]any{
		"Config": map[string]any{
			"Labels": map[string]string{
				"ssh-mobile.agent.account": accountID,
				"ssh-mobile.agent.egress":  string(egress),
			},
			"Env": []string{"SANDBOX_INTERNAL_TOKEN=" + token},
		},
		"State": map[string]any{"Running": running},
		"NetworkSettings": map[string]any{
			"Ports": map[string]any{
				"8081/tcp": []map[string]string{
					{"HostIp": "127.0.0.1", "HostPort": hostPort},
				},
			},
		},
	}
	raw, err := json.Marshal([]any{entry})
	if err != nil {
		t.Fatalf("marshal inspect payload: %v", err)
	}
	return string(raw)
}

func TestDockerRejectsInvalidSpec(t *testing.T) {
	d := &DockerDriver{}
	if _, err := d.Ensure(context.Background(), SandboxSpec{}); err == nil {
		t.Fatal("invalid spec allowed")
	}
	if err := d.Stop(context.Background(), ""); err == nil {
		t.Fatal("invalid account allowed")
	}
	if err := d.Destroy(context.Background(), "", false); err == nil {
		t.Fatal("invalid account destroy allowed")
	}
}

func TestBoundedTrialRuntime(t *testing.T) {
	d := DockerDriver{HostProvider: true, MemoryMB: 512}
	spec := SandboxSpec{MemoryLimitMB: 2048}
	args, err := d.runtimeOptions(&spec, "model.example")
	if err != nil || len(args) != 2 || args[1] != "model.example:host-gateway" || spec.MemoryLimitMB != 512 {
		t.Fatal("missing provider mapping or trial cap")
	}
	d.MemoryMB = 8192
	if _, err = d.runtimeOptions(&spec, "model.example"); err == nil {
		t.Fatal("must not raise cap")
	}
}

func TestDockerEnsureCreateStatusStopDestroyAndProxy(t *testing.T) {
	var sawAuth string
	sandboxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			w.WriteHeader(http.StatusOK)
		case "/activity":
			if r.Header.Get("Authorization") != "Bearer "+testInternalToken {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("3"))
		case "/ws":
			sawAuth = r.Header.Get("Authorization")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer sandboxSrv.Close()
	parsed, err := url.Parse(sandboxSrv.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	port := parsed.Port()
	payload := inspectPayload(t, "acct-1", EgressModeBlacklist, true, port, testInternalToken)

	stateDir := t.TempDir()
	logPath := installFakeDocker(t, `
STATE_FILE="`+stateDir+`/exists"
case "$1" in
  ps)
    if [[ -f "$STATE_FILE" ]]; then echo "sb-acct-1"; fi
    ;;
  run)
    touch "$STATE_FILE"
    echo "cid-1"
    ;;
  container)
    if [[ "$2" == "inspect" ]]; then
      cat <<'JSON'
`+payload+`
JSON
    fi
    ;;
  start|stop|rm|volume)
    echo "ok"
    ;;
  *)
    exit 1
    ;;
esac`)

	spec := SandboxSpec{
		AccountID:     "acct-1",
		Image:         "ssh-mobile/agent-sandbox:test",
		EgressMode:    EgressModeBlacklist,
		EgressNetwork: "agent_egress_net",
		CPUQuotaCores: 1,
		MemoryLimitMB: 1024,
		PidsLimit:     128,
		VolumeQuotaGB: 10,
	}
	driver := &DockerDriver{Provider: "https://api.example.invalid"}

	// Reject non-HTTPS provider URL before touching Docker.
	badDriver := &DockerDriver{Provider: "http://api.example.invalid"}
	if _, err := badDriver.Ensure(context.Background(), spec); err == nil {
		t.Fatal("expected HTTPS provider rejection")
	}

	info, err := driver.Ensure(context.Background(), spec)
	if err != nil || info.State != StateRunning || info.Endpoint != "" {
		t.Fatalf("Ensure create unexpected result: %+v, err=%v", info, err)
	}

	// Re-ensuring with a different egress mode must fail closed.
	mismatchSpec := spec
	mismatchSpec.EgressMode = EgressModeWhitelist
	if _, err := driver.Ensure(context.Background(), mismatchSpec); err == nil {
		t.Fatal("expected policy reconciliation error")
	}

	status, exists, err := driver.Status(context.Background(), "acct-1")
	if err != nil || !exists || status.ActiveRuns != 3 || status.Endpoint != "" {
		t.Fatalf("Status unexpected result: %+v exists=%v err=%v", status, exists, err)
	}

	// Proxy must fail closed without WebSocket upgrade header and inject container token when upgrading.
	recBad := httptest.NewRecorder()
	driver.Proxy(recBad, httptest.NewRequest(http.MethodGet, "/internal/sandboxes/acct-1/ws", nil), "acct-1")
	if recBad.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 without upgrade header, got %d", recBad.Code)
	}
	upgradeReq := httptest.NewRequest(http.MethodGet, "/internal/sandboxes/acct-1/ws", nil)
	upgradeReq.Header.Set("Upgrade", "websocket")
	recOK := httptest.NewRecorder()
	driver.Proxy(recOK, upgradeReq, "acct-1")
	if recOK.Code != http.StatusOK || sawAuth != "Bearer "+testInternalToken {
		t.Fatalf("Proxy unexpected result: code=%d auth=%q", recOK.Code, sawAuth)
	}

	if err := driver.Stop(context.Background(), "acct-1"); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if err := driver.Destroy(context.Background(), "acct-1", true); err != nil {
		t.Fatalf("Destroy failed: %v", err)
	}

	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read docker log: %v", err)
	}
	logText := string(logBytes)
	for _, needle := range []string{"run ", "stop sb-acct-1", "rm -f sb-acct-1", "volume rm agent-ws-acct-1"} {
		if !strings.Contains(logText, needle) {
			t.Fatalf("expected docker invocation %q in log:\n%s", needle, logText)
		}
	}
}

func TestDockerInspectRejectsMismatchAndStartsStopped(t *testing.T) {
	wrongOwner := inspectPayload(t, "other-acct", EgressModeBlacklist, false, "", testInternalToken)
	installFakeDocker(t, "cat <<'JSON'\n"+wrongOwner+"\nJSON")
	if _, _, err := inspect(context.Background(), "acct-1"); err == nil {
		t.Fatal("expected ownership mismatch")
	}

	badBinding := inspectPayload(t, "acct-1", EgressModeBlacklist, true, "8081", "short")
	installFakeDocker(t, "cat <<'JSON'\n"+badBinding+"\nJSON")
	if _, _, err := inspect(context.Background(), "acct-1"); err == nil {
		t.Fatal("expected invalid binding error")
	}

	// Simulate a stopped container that becomes running after `docker start`.
	sandboxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer sandboxSrv.Close()
	parsed, _ := url.Parse(sandboxSrv.URL)
	stoppedJSON := inspectPayload(t, "acct-1", EgressModeBlacklist, false, parsed.Port(), testInternalToken)
	runningJSON := inspectPayload(t, "acct-1", EgressModeBlacklist, true, parsed.Port(), testInternalToken)
	flagDir := t.TempDir()
	installFakeDocker(t, `
STARTED="`+flagDir+`/started"
case "$1" in
  ps) echo "sb-acct-1" ;;
  start) touch "$STARTED" ;;
  container)
    if [[ -f "$STARTED" ]]; then
      cat <<'JSON'
`+runningJSON+`
JSON
    else
      cat <<'JSON'
`+stoppedJSON+`
JSON
    fi
    ;;
  *) exit 1 ;;
esac`)
	driver := &DockerDriver{Provider: "https://api.example.invalid"}
	spec := SandboxSpec{
		AccountID:     "acct-1",
		Image:         "ssh-mobile/agent-sandbox:test",
		EgressMode:    EgressModeBlacklist,
		EgressNetwork: "agent_egress_net",
		CPUQuotaCores: 1,
		MemoryLimitMB: 1024,
		PidsLimit:     128,
		VolumeQuotaGB: 10,
	}
	info, err := driver.Ensure(context.Background(), spec)
	if err != nil || info.State != StateRunning {
		t.Fatalf("expected Ensure to start stopped container, got %+v err=%v", info, err)
	}
}
