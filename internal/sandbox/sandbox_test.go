package sandbox

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// These tests need Docker.
func needDocker(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Docker")
	}
	if err := exec.Command("docker", "version").Run(); err != nil {
		t.Skip("Docker does not run")
	}
	if out, err := exec.Command("docker", "pull", "--quiet", RunImage).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func shell(script string, input Files) Job {
	return Job{Image: RunImage, Command: []string{"sh", "-c", script}, Input: input, Timeout: time.Minute, Limit: 1 << 20}
}

func TestFilesGoInAndOut(t *testing.T) {
	needDocker(t)
	input := Files{"a/b.txt": []byte("hello"), "empty": {}}
	out, err := Run(t.Context(), shell("mkdir /tmp/x && cd /tmp/x && tar xf - && echo more >c && tar cf - .", input))
	if err != nil {
		t.Fatal(err)
	}
	if string(out["a/b.txt"]) != "hello" || string(out["c"]) != "more\n" || len(out) != 3 {
		t.Errorf("got %q", out)
	}
}

func TestNoNetwork(t *testing.T) {
	needDocker(t)
	out, err := Run(t.Context(), shell("cd /tmp; ls /sys/class/net >net; tar cf - net", nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(out["net"])) {
		if strings.HasPrefix(name, "eth") {
			t.Errorf("there is a network: %s", name)
		}
	}
}

func TestLimits(t *testing.T) {
	needDocker(t)
	slow := shell("sleep 60", nil)
	slow.Timeout = 3 * time.Second
	if _, err := Run(t.Context(), slow); !errors.Is(err, ErrTimeout) {
		t.Errorf("a slow container: %v", err)
	}
	if out, err := Run(t.Context(), shell("head -c 3000000 /dev/zero", nil)); err == nil {
		t.Errorf("too much output: %d files", len(out))
	}
	if _, err := Run(t.Context(), shell("echo broken >&2; exit 3", nil)); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("a failing command: %v", err)
	}
}

func TestTarBombIsHarmless(t *testing.T) {
	data, err := pack(Files{"../../up": []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	// Files stay in memory, so a name that leaves the folder is only a name.
	files, err := unpack(data)
	if err != nil || string(files["../../up"]) != "x" {
		t.Errorf("%q, %v", files, err)
	}
	if _, err := unpack([]byte("this is not a tar stream, but a text that is a bit longer than nothing")); err == nil {
		t.Error("no error for other data")
	}
}
