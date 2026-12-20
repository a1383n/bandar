package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestAPTClient(t *testing.T) {
	if os.Getenv("BANDAR_APT_E2E") != "1" {
		t.Skip("set BANDAR_APT_E2E=1 to run the local APT client test")
	}
	for _, tool := range []string{"apt-get", "gpgv", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatal(err)
		}
	}
	fixture, err := filepath.Abs("../fixtures/apt")
	if err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewServer(http.FileServer(http.Dir(filepath.Join(fixture, "repo"))))
	defer origin.Close()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bandar")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/bandar")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	config := filepath.Join(dir, "bandar.yaml")
	body := fmt.Sprintf("listen: 127.0.0.1:0\ndata: %q\nrepositories:\n  - name: test\n    type: apt\n    upstream: %q\n    allow_private: true\n    keyring: %q\n", filepath.Join(dir, "data"), origin.URL, filepath.Join(fixture, "archive.gpg"))
	write(t, config, body)
	command := exec.Command(bin, "serve", "-config", config)
	stderr, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		command.Process.Signal(os.Interrupt)
		if err := command.Wait(); err != nil {
			t.Error(err)
		}
	}()
	addr := listenAddress(t, stderr)
	state := filepath.Join(dir, "apt")
	for _, sub := range []string{"lists/partial", "cache/archives/partial", "empty"} {
		if err = os.MkdirAll(filepath.Join(state, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	sources := filepath.Join(state, "sources.list")
	write(t, sources, fmt.Sprintf("deb [arch=amd64 signed-by=%s] http://%s/repositories/test stable main\n", filepath.Join(fixture, "archive.gpg"), addr))
	status := filepath.Join(state, "status")
	write(t, status, "")
	args := []string{"-o", "Dir::Etc::sourcelist=" + sources, "-o", "Dir::Etc::sourceparts=" + filepath.Join(state, "empty"), "-o", "Dir::State::lists=" + filepath.Join(state, "lists"), "-o", "Dir::State::status=" + status, "-o", "Dir::Cache=" + filepath.Join(state, "cache"), "-o", "APT::Architecture=amd64", "-o", "Acquire::Languages=none", "-o", "Acquire::Retries=0", "-o", "Acquire::http::Timeout=5"}
	apt := func(action ...string) {
		t.Helper()
		cmd := exec.Command("apt-get", append(append([]string{}, args...), action...)...)
		cmd.Dir = dir
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apt %v: %v\n%s", action, err, data)
		}
	}
	client := http.Client{Timeout: 5 * time.Second}
	for _, name := range []string{"Release", "Release.gpg"} {
		response, err := client.Get("http://" + addr + "/repositories/test/dists/stable/" + name)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("%s returned %d", name, response.StatusCode)
		}
	}
	apt("update")
	apt("download", "bandar-fixture")
	if err = os.Remove(filepath.Join(dir, "bandar-fixture_1.0_all.deb")); err != nil {
		t.Fatal(err)
	}
	origin.Close()
	apt("download", "bandar-fixture")
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func listenAddress(t *testing.T, stderr io.Reader) string {
	t.Helper()
	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			var message struct {
				Listen string `json:"listen"`
			}
			if json.Unmarshal(scanner.Bytes(), &message) == nil && message.Listen != "" {
				select {
				case ready <- message.Listen:
				default:
				}
			}
		}
		close(ready)
	}()
	select {
	case addr := <-ready:
		if addr != "" {
			return addr
		}
	case <-time.After(10 * time.Second):
	}
	t.Fatal("Bandar did not report a listen address")
	return ""
}
