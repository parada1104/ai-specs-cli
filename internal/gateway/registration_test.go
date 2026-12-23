package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// withUsers sets whether the gateway's database has users.
func withUsers(t *testing.T, exist bool) {
	t.Helper()
	before := hasUsers
	t.Cleanup(func() { hasUsers = before })
	hasUsers = func(context.Context, string, Options) (bool, error) { return exist, nil }
}

// composeLog records each `compose up` ("open" or "closed", by the file it
// starts) and each `compose stop`. A command with a finished context fails.
type composeLog struct{ steps []string }

func (l *composeLog) runner(t *testing.T, home string) func(context.Context, string, []string, io.Writer, io.Writer) error {
	return func(ctx context.Context, _ string, args []string, _, _ io.Writer) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch args[len(args)-1] {
		case "-d":
			l.steps = append(l.steps, composeState(t, home))
		case "stop":
			l.steps = append(l.steps, "stop")
		}
		return nil
	}
}

func composeState(t *testing.T, home string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(home, composeDirName, composeFileName))
	if err != nil {
		t.Fatal(err)
	}
	ui := strings.Contains(string(body), "      BOOTSTRAP_DISABLE_REGISTRATION_UI: \"true\"\n")
	sso := strings.Contains(string(body), "      BOOTSTRAP_DISABLE_REGISTRATION_SSO: \"true\"\n")
	switch {
	case ui && sso:
		return "closed"
	case !ui && !sso:
		return "open"
	}
	return "half open"
}

// MetaMCP sets registration from its environment on every start, so the container
// is opened only while it has no user, and never left that way.
func TestGatewayUpOpensSignUpOnlyToCreateTheAdministrator(t *testing.T) {
	for _, tc := range []struct {
		name            string
		users, live     bool
		badPassword     bool // sign-in and sign-up are refused
		brokenEnv       bool // ai-specs.env cannot be written, after the administrator exists
		want            string
		signUps         int
		wantErr, wantUp bool
	}{
		{name: "first boot", want: "open closed", signUps: 1},
		{name: "stopped, administrator exists", users: true, want: "closed"},
		{name: "stopped, wrong administrator password", users: true, badPassword: true, want: "closed", signUps: 1, wantErr: true},
		{name: "live, administrator exists", users: true, live: true, want: "closed"},
		{name: "live, first boot was cut short", live: true, want: "open closed", signUps: 1},
		{name: "sign-up refused", badPassword: true, want: "open stop", signUps: 1, wantErr: true},
		{name: "failure after the administrator exists", brokenEnv: true, want: "open stop", signUps: 1, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolatedCredentials(t)
			withUsers(t, tc.users)
			fake := newFakeGateway(t)
			fake.noAdmin, fake.rejectNew = !tc.users || tc.badPassword, tc.badPassword
			root, home := managedProject(t, fake.srv.URL), t.TempDir()
			if tc.brokenEnv {
				if err := os.Mkdir(filepath.Join(root, "ai-specs.env"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			info := adminInfo(fake.srv.URL)
			info.Reachable = tc.live
			var log composeLog
			_, err := Up(context.Background(), root, info, Options{Home: home, Runner: log.runner(t, home), Recreate: tc.live, Interval: time.Millisecond})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want an error: %v", err, tc.wantErr)
			}
			if got := strings.Join(log.steps, " "); got != tc.want {
				t.Errorf("steps = %q, want %q", got, tc.want)
			}
			if fake.signUps != tc.signUps {
				t.Errorf("sign-ups = %d, want %d", fake.signUps, tc.signUps)
			}
			if got := composeState(t, home); got != "closed" {
				t.Errorf("the compose left on disk is %s", got)
			}
		})
	}
}

// Ctrl-C while the first boot waits must not leave an open gateway running.
func TestGatewayUpInterruptedFirstBootStops(t *testing.T) {
	isolatedCredentials(t)
	withUsers(t, false)
	root, home := managedProject(t, "http://127.0.0.1:1"), t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	var log composeLog
	run := log.runner(t, home)
	_, err := Up(ctx, root, adminInfo("http://127.0.0.1:1"), Options{Home: home, Interval: time.Millisecond,
		Runner: func(c context.Context, name string, args []string, out, errOut io.Writer) error {
			err := run(c, name, args, out, errOut)
			cancel()
			return err
		}})
	if !errors.Is(err, context.Canceled) || strings.Join(log.steps, " ") != "open stop" || composeState(t, home) != "closed" {
		t.Fatalf("err = %v, steps = %v, compose %s", err, log.steps, composeState(t, home))
	}
}

func TestGatewayUpDoesNotStartWithoutKnowingItsUsers(t *testing.T) {
	isolatedCredentials(t)
	before := hasUsers
	t.Cleanup(func() { hasUsers = before })
	hasUsers = func(context.Context, string, Options) (bool, error) { return false, errors.New("no database") }
	home := t.TempDir()
	var log composeLog
	_, err := Up(context.Background(), managedProject(t, "http://127.0.0.1:1"), adminInfo("http://127.0.0.1:1"), Options{Home: home, Runner: log.runner(t, home)})
	if err == nil || len(log.steps) != 0 || composeState(t, home) != "closed" {
		t.Fatalf("err = %v, steps = %v", err, log.steps)
	}
}

func TestDatabaseHasUsers(t *testing.T) {
	for _, tc := range []struct {
		name, table, users string
		notReady           int // failing queries before the database answers
		want, wantErr      bool
	}{
		{name: "empty database"},
		{name: "schema without users", table: "users", users: "f"},
		{name: "users", table: "users", users: "t", want: true},
		{name: "starting", table: "users", users: "t", notReady: 2, want: true},
		{name: "never ready", notReady: 1 << 30, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			failures := tc.notReady
			got, err := databaseHasUsers(context.Background(), "/c.yml", Options{Timeout: 50 * time.Millisecond, Interval: time.Millisecond,
				Runner: func(_ context.Context, _ string, args []string, out, errOut io.Writer) error {
					calls = append(calls, strings.Join(args, " "))
					if !slices.Contains(args, "exec") {
						return nil
					}
					if failures > 0 {
						failures--
						_, _ = io.WriteString(errOut, "the database system is starting up\n")
						return errors.New("exit status 2")
					}
					answer := tc.users
					if strings.Contains(args[len(args)-1], "to_regclass") {
						answer = tc.table
					}
					_, _ = io.WriteString(out, answer+"\n")
					return nil
				}, Out: &bytes.Buffer{}})
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("= (%v, %v), want (%v, error %v)", got, err, tc.want, tc.wantErr)
			}
			if tc.wantErr && !strings.Contains(err.Error(), "starting up") {
				t.Errorf("error %q lacks the database's reason", err)
			}
			if !strings.HasSuffix(calls[0], " up -d postgres") {
				t.Errorf("first call = %q, want only the database started", calls[0])
			}
		})
	}
}
