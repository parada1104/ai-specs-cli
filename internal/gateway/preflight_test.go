package gateway

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-specs.dev/ai-specs/internal/sync"
)

// dockerAnswers fakes a docker whose server reports arch; fail names the
// subcommand that returns err.
func dockerAnswers(calls *[]string, arch, fail string, err error) func(context.Context, string, []string, io.Writer, io.Writer) error {
	return func(_ context.Context, _ string, args []string, stdout, stderr io.Writer) error {
		if calls != nil {
			*calls = append(*calls, strings.Join(args, " "))
		}
		if fail != "" && args[0] == fail {
			_, _ = io.WriteString(stderr, "Cannot connect to the Docker daemon\nsecond line\n")
			return err
		}
		if args[0] == "version" {
			_, _ = io.WriteString(stdout, arch+"\n")
		}
		return nil
	}
}

func TestPreflightNamesEachCause(t *testing.T) {
	failed := errors.New("exit status 1")
	cases := []struct {
		name, arch, fail string
		err              error
		want             []string
	}{
		{"no docker", "arm64", "compose", &exec.Error{Name: "docker", Err: exec.ErrNotFound}, []string{"docker is not installed"}},
		{"no compose", "arm64", "compose", failed, []string{"Docker Compose v2 is missing"}},
		{"daemon down", "arm64", "version", failed, []string{"daemon does not answer (Cannot connect to the Docker daemon)"}},
		{"amd64 pin", "amd64", "", nil, []string{"no amd64 build yet", "your Docker is fine", sync.GatewayMetaMCPCommit,
			"[recipes.mcp-gateway.config] image", `runtime = "local"`}},
	}
	for _, c := range cases {
		err := Preflight(context.Background(), Info{}, Options{Runner: dockerAnswers(nil, c.arch, c.fail, c.err)})
		for _, want := range c.want {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error = %v, want it to contain %q", c.name, err, want)
			}
		}
	}
}

func TestPreflightAcceptsArm64CustomImagesAndOtherRuntimes(t *testing.T) {
	for _, info := range []Info{{}, {Image: "metamcp:local"}} {
		arch := "arm64"
		if info.Image != "" {
			arch = "amd64"
		}
		if err := Preflight(context.Background(), info, Options{Runner: dockerAnswers(nil, arch, "", nil)}); err != nil {
			t.Errorf("%+v on %s: %v", info, arch, err)
		}
	}
	if err := Preflight(context.Background(), Info{Runtime: "local"}, Options{Runner: dockerAnswers(nil, "", "compose", errors.New("x"))}); err != nil {
		t.Errorf("runtime local needs no docker: %v", err)
	}
}

// A release published for both platforms needs only the pin to change.
func TestPreflightAcceptsAmd64WhenThePinPublishesIt(t *testing.T) {
	platforms := sync.GatewayMetaMCPPin.Platforms
	t.Cleanup(func() { sync.GatewayMetaMCPPin.Platforms = platforms })
	sync.GatewayMetaMCPPin.Platforms = []string{"amd64", "arm64"}
	if err := Preflight(context.Background(), Info{}, Options{Runner: dockerAnswers(nil, "amd64", "", nil)}); err != nil {
		t.Fatalf("Preflight: %v", err)
	}
}

// The refusal comes before the compose, the artifacts and any pull.
func TestGatewayUpRefusesAmd64BeforeChangingAnything(t *testing.T) {
	upPreflight = Preflight
	t.Cleanup(func() { upPreflight = func(context.Context, Info, Options) error { return nil } })
	home := t.TempDir()
	var calls []string
	_, err := Up(context.Background(), managedProject(t, "http://127.0.0.1:1"),
		Info{Active: true, Base: "http://127.0.0.1:1", Local: true, Slug: "my-app"},
		Options{Home: home, Runner: dockerAnswers(&calls, "amd64", "", nil),
			InstallContainerArtifact: func(string, string) error { t.Fatal("installed an artifact"); return nil },
		})
	if err == nil || !strings.Contains(err.Error(), "no amd64 build") {
		t.Fatalf("error = %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("docker calls = %v, want the two checks only", calls)
	}
	if _, err := os.Stat(filepath.Join(home, "metamcp")); !os.IsNotExist(err) {
		t.Fatalf("wrote under %s (stat err = %v)", home, err)
	}
}
