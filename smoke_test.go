package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
)

// Opt-in live check: ONECLAW_SMOKE=1 go test -run Smoke -v   (needs .env exported; uses 3-4 API calls)
func TestSmokeLive(t *testing.T) {
	if os.Getenv("ONECLAW_SMOKE") != "1" {
		t.Skip("set ONECLAW_SMOKE=1 to hit the live 1Claw API")
	}
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"--map", "DB_URL=go-vault-exec/db/url", "--", "sh", "-c", `echo "len=${#DB_URL}"`}, os.Getenv, os.Environ(), nil, &out, &errb)
	if code != 0 || !strings.HasPrefix(out.String(), "len=") {
		t.Fatalf("allowed path: code=%d err=%q", code, errb.String())
	}
	errb.Reset()
	code = run(context.Background(), []string{"--map", "X=other/not-yours", "--", "true"}, os.Getenv, os.Environ(), nil, &out, &errb)
	if code != 1 || !strings.Contains(errb.String(), "403") {
		t.Fatalf("out-of-scope path: code=%d err=%q", code, errb.String())
	}
}
