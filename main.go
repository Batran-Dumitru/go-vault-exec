// vault-exec: run a command with secrets from a 1Claw vault injected into ITS environment only.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	oneclaw "github.com/1clawAI/1claw-go-sdk"
)

const keyVar = "ONECLAW_AGENT_API_KEY"

var (
	nameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pathRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
)

type mapping struct{ name, path string }

type mapFlag []mapping

func (m *mapFlag) String() string { return "" }

// Set validates NAME=path at the trust boundary: NAME becomes an env var, path becomes a URL path.
func (m *mapFlag) Set(s string) error {
	name, path, ok := strings.Cut(s, "=")
	if !ok || !nameRe.MatchString(name) {
		return fmt.Errorf("--map %q: want NAME=path with NAME like DB_URL", s)
	}
	if !pathRe.MatchString(path) || strings.Contains("/"+path+"/", "/../") || strings.Contains("/"+path+"/", "/./") {
		return fmt.Errorf("--map %q: path must be segments of [A-Za-z0-9._-] joined by /, no . or ..", s)
	}
	for _, e := range *m {
		if e.name == name {
			return fmt.Errorf("--map: %s is mapped twice", name)
		}
	}
	*m = append(*m, mapping{name, path})
	return nil
}

// explain turns an SDK error into one clear line. It never includes secret values.
func explain(path string, err error) error {
	var api *oneclaw.APIError
	if !errors.As(err, &api) {
		return fmt.Errorf("%s: %w", path, err)
	}
	status, _ := strconv.Atoi(strings.Fields(api.Message + " 0")[0])
	var pd struct{ Detail string }
	_ = json.Unmarshal(api.Body, &pd)
	switch status {
	case 402:
		return fmt.Errorf("%s: 402 quota or payment problem on the 1Claw account, stopping (%s)", path, pd.Detail)
	case 403:
		return fmt.Errorf("%s: 403 denied, the agent has no policy that allows reading this path (%s)", path, pd.Detail)
	case 404:
		return fmt.Errorf("%s: 404 secret not found", path)
	}
	return fmt.Errorf("%s: %s %s", path, api.Message, pd.Detail)
}

// childEnv is the parent env minus the agent key, plus the secrets. Later entries win.
func childEnv(parent []string, secrets map[string]string) []string {
	env := make([]string, 0, len(parent)+len(secrets))
	for _, kv := range parent {
		if !strings.HasPrefix(kv, keyVar+"=") {
			env = append(env, kv)
		}
	}
	for k, v := range secrets {
		env = append(env, k+"="+v)
	}
	return env
}

// agentToken calls POST /v1/auth/agent-token directly: the SDK's Auth.AgentToken rejects the live
// response ("unknown field agent_id"), so only the exchange bypasses the SDK.
func agentToken(ctx context.Context, base, key, agentID string) (string, error) {
	body := map[string]string{"api_key": key}
	if agentID != "" {
		body["agent_id"] = agentID
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", base+"/v1/auth/agent-token", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out struct {
		AccessToken string `json:"access_token"`
		Detail      string `json:"detail"`
	}
	_ = json.Unmarshal(data, &out)
	if resp.StatusCode != 200 || out.AccessToken == "" {
		return "", fmt.Errorf("%s %s", resp.Status, out.Detail)
	}
	return out.AccessToken, nil
}

func run(ctx context.Context, args []string, getenv func(string) string, parentEnv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vault-exec", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var maps mapFlag
	fs.Var(&maps, "map", "NAME=path: expose the 1Claw secret at `path` to the child as $NAME (repeatable)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: vault-exec --map NAME=path [--map ...] -- command [args...]")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cmdArgs := fs.Args()
	if len(maps) == 0 || len(cmdArgs) == 0 {
		fs.Usage()
		return 2
	}
	key := getenv(keyVar)
	if key == "" {
		fmt.Fprintln(stderr, "vault-exec: "+keyVar+" is not set")
		return 2
	}
	// Resolve the command first so a typo fails before any vault call is spent.
	bin, err := exec.LookPath(cmdArgs[0])
	if err != nil {
		fmt.Fprintln(stderr, "vault-exec:", err)
		return 127
	}

	base := getenv("ONECLAW_BASE_URL")
	if base == "" {
		base = "https://api.1claw.co" // the SDK's own default is http://localhost:8443
	}
	opts := []oneclaw.Option{oneclaw.WithBaseURL(base)}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Exchange the agent key for a JWT once, then use the JWT only.
	jwt, err := agentToken(ctx, base, key, getenv("ONECLAW_AGENT_ID"))
	if err != nil {
		fmt.Fprintln(stderr, "vault-exec: agent token:", err)
		return 1
	}
	client, _ := oneclaw.New(append(opts, oneclaw.WithToken(jwt))...)

	vault := getenv("ONECLAW_VAULT_ID")
	if vault == "" {
		vs, err := client.Vaults.List(ctx)
		if err != nil || len(vs.Vaults) != 1 {
			fmt.Fprintln(stderr, "vault-exec: set ONECLAW_VAULT_ID (could not pick exactly one vault)")
			return 2
		}
		vault = vs.Vaults[0].ID
	}

	secrets := map[string]string{}
	for _, m := range maps {
		s, err := client.Secrets.Get(ctx, vault, m.path)
		if err != nil {
			fmt.Fprintln(stderr, "vault-exec:", explain(m.path, err))
			return 1
		}
		if strings.ContainsRune(s.Value, 0) {
			fmt.Fprintf(stderr, "vault-exec: %s: value contains a NUL byte, cannot be an env var\n", m.path)
			return 1
		}
		secrets[m.name] = s.Value
	}

	cmd := exec.Command(bin, cmdArgs[1:]...)
	cmd.Env = childEnv(parentEnv, secrets)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			if c := ee.ExitCode(); c >= 0 {
				return c
			}
			return 130 // killed by a signal
		}
		fmt.Fprintln(stderr, "vault-exec:", err)
		return 126
	}
	return 0
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Environ(), os.Stdin, os.Stdout, os.Stderr))
}
