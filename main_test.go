package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Fixture values are plain words on purpose: no key-shaped strings.
const (
	vault   = "00000000-0000-4000-8000-000000000001"
	secret  = "postgres://demo_user:fixture-password@db.example.test:5432/orders"
	agentKV = "ONECLAW_AGENT_API_KEY=fixture-agent-key"
)

// mock serves the token exchange and secrets under go-vault-exec/; anything else is 403.
func mock(t *testing.T, status map[string]int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/v1/auth/agent-token":
			w.Write([]byte(`{"access_token":"fixture-jwt","token_type":"Bearer","expires_in":300}`))
		case r.Header.Get("Authorization") != "Bearer fixture-jwt":
			w.WriteHeader(401)
		case strings.HasPrefix(r.URL.Path, "/v1/vaults/"+vault+"/secrets/go-vault-exec/"):
			if c := status[r.URL.Path]; c != 0 {
				w.WriteHeader(c)
				w.Write([]byte(`{"title":"x","detail":"mock detail"}`))
				return
			}
			w.Write([]byte(`{"id":"00000000-0000-4000-8000-000000000002","path":"p","type":"password","value":"` + secret + `","version":1,"created_at":"2026-12-13T00:00:00Z"}`))
		default:
			w.WriteHeader(403)
			w.Write([]byte(`{"title":"Forbidden","detail":"no policy for this path"}`))
		}
	}))
}

func runWith(t *testing.T, srv *httptest.Server, key bool, args ...string) (int, string, string) {
	env := map[string]string{"ONECLAW_BASE_URL": srv.URL, "ONECLAW_VAULT_ID": vault}
	parent := []string{"PATH=/usr/bin:/bin"}
	if key {
		env["ONECLAW_AGENT_API_KEY"] = "fixture-agent-key"
		parent = append(parent, agentKV)
	}
	var out, errb bytes.Buffer
	code := run(context.Background(), args, func(k string) string { return env[k] }, parent, nil, &out, &errb)
	return code, out.String(), errb.String()
}

func TestInjectsOnlyIntoChildAndHidesKey(t *testing.T) {
	srv := mock(t, nil)
	defer srv.Close()
	code, out, errs := runWith(t, srv, true, "--map", "DB_URL=go-vault-exec/db/url", "--", "sh", "-c", `echo "len=${#DB_URL} key=[$ONECLAW_AGENT_API_KEY]"`)
	if code != 0 || out != "len="+strconv.Itoa(len(secret))+" key=[]\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if strings.Contains(out+errs, secret) {
		t.Fatal("secret leaked to output")
	}
	if _, set := os.LookupEnv("DB_URL"); set {
		t.Fatal("secret leaked into the parent process env")
	}
}

func TestChildExitCodePropagates(t *testing.T) {
	srv := mock(t, nil)
	defer srv.Close()
	if code, _, _ := runWith(t, srv, true, "--map", "A=go-vault-exec/a", "--", "sh", "-c", "exit 7"); code != 7 {
		t.Fatalf("code=%d", code)
	}
}

func TestForbiddenPathStopsBeforeChildStarts(t *testing.T) {
	srv := mock(t, nil)
	defer srv.Close()
	marker := t.TempDir() + "/ran"
	code, _, errs := runWith(t, srv, true, "--map", "A=go-vault-exec/a", "--map", "B=other/db/password", "--", "sh", "-c", "touch "+marker)
	if code != 1 || !strings.Contains(errs, "403 denied") || !strings.Contains(errs, "other/db/password") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("child ran despite the 403")
	}
}

func TestPaymentRequiredIsReported(t *testing.T) {
	srv := mock(t, map[string]int{"/v1/vaults/" + vault + "/secrets/go-vault-exec/a": 402})
	defer srv.Close()
	code, _, errs := runWith(t, srv, true, "--map", "A=go-vault-exec/a", "--", "true")
	if code != 1 || !strings.Contains(errs, "402") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestBadInputRejected(t *testing.T) {
	srv := mock(t, nil)
	defer srv.Close()
	for _, args := range [][]string{
		{"--map", "1BAD=go-vault-exec/a", "--", "true"},
		{"--map", "A=go-vault-exec/../x", "--", "true"},
		{"--map", "A=/abs", "--", "true"},
		{"--map", "A=go-vault-exec/a?x=1", "--", "true"},
		{"--map", "A=p", "--map", "A=q", "--", "true"},
		{"--map", "A=p"},
		{"--", "true"},
	} {
		if code, _, _ := runWith(t, srv, true, args...); code != 2 {
			t.Errorf("%v: code=%d, want 2", args, code)
		}
	}
	if code, _, _ := runWith(t, srv, false, "--map", "A=p", "--", "true"); code != 2 {
		t.Errorf("missing key: code=%d, want 2", code)
	}
	if code, _, _ := runWith(t, srv, true, "--map", "A=p", "--", "no-such-binary-xyz"); code != 127 {
		t.Errorf("missing binary: code=%d, want 127", code)
	}
}
