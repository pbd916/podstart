package main

import (
	"encoding/json"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestMain runs main instead of the tests when runMain starts this binary
// again: main may exit the process, which a test cannot survive.
func TestMain(m *testing.M) {
	if os.Getenv("PODSTART_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runMain runs the plugin's main in a process of its own.
func runMain(t *testing.T, args ...string) (stdout, stderr string, status int) {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "PODSTART_TEST_MAIN=1")
	// Under go test -cover, the process writes its coverage where the test's
	// own is merged, so that main counts.
	if dir := flag.Lookup("test.gocoverdir"); dir != nil && dir.Value.String() != "" {
		cmd.Env = append(cmd.Env, "GOCOVERDIR="+dir.Value.String())
	}
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

func TestMainExits(t *testing.T) {
	out, errOut, status := runMain(t)
	if out != "" || errOut != "error: expected a pod name, e.g. kubectl podstart openbao-0\n" || status != 1 {
		t.Errorf("without a pod: status %d, stdout %q, stderr %q", status, out, errOut)
	}
	out, errOut, status = runMain(t, "--help")
	if !strings.HasPrefix(out, "Usage: kubectl podstart POD [flags]\n") || !strings.Contains(out, "--kubeconfig") || errOut != "" || status != 0 {
		t.Errorf("with --help: status %d, stdout %q, stderr %q", status, out, errOut)
	}
}

func TestMainKeepsEscapeSequencesOutOfErrors(t *testing.T) {
	_, errOut, status := runMain(t, "--kubeconfig", file(t, "config", ""), "--server", fakeAPI(t), "-n", "team", "escape-0")
	if errOut != "error: denied [2Jby policy\n" || status != 1 {
		t.Errorf("status %d, stderr %q", status, errOut)
	}
}

// fakeAPI serves two pods in the namespace team. The events of web-0 can be
// listed by its UID; listing them any other way, or listing those of
// hidden-0, is forbidden. Reading escape-0 is forbidden too, by a message
// that holds an escape sequence.
func fakeAPI(t *testing.T) string {
	web := newPod("web-0", 0, 1,
		condition(corev1.PodScheduled, corev1.ConditionTrue, 0),
		condition(corev1.PodReady, corev1.ConditionTrue, 2),
	)
	web.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Pod"}
	web.Namespace, web.UID = "team", "uid-1"
	hidden := web.DeepCopy()
	hidden.Name, hidden.UID = "hidden-0", "uid-2"
	events := corev1.EventList{
		TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "EventList"},
		Items:    []corev1.Event{event("Started", "spec.containers{app}", 1)},
	}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var body any
		switch r.URL.Path {
		case "/api/v1/namespaces/team/pods/web-0":
			body = web
		case "/api/v1/namespaces/team/pods/hidden-0":
			body = hidden
		case "/api/v1/namespaces/team/events":
			if r.URL.Query().Get("fieldSelector") != "involvedObject.uid=uid-1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			body = events
		case "/api/v1/namespaces/team/pods/escape-0":
			w.WriteHeader(http.StatusForbidden)
			body = metav1.Status{
				TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"},
				Status:   metav1.StatusFailure,
				Reason:   metav1.StatusReasonForbidden,
				Message:  "denied\x1b[2Jby policy",
				Code:     http.StatusForbidden,
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(api.Close)
	return api.URL
}

// file writes a file for the test, so that it never reads ~/.kube/config.
func file(t *testing.T, name, content string) string {
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	var out strings.Builder
	err := run([]string{"--kubeconfig", file(t, "config", ""), "--server", fakeAPI(t), "-n", "team", "web-0"}, &out)
	if err != nil {
		t.Fatal(err)
	}
	want := `web-0  ready in 2s
     0s  PodScheduled  ▏
     0s  Started       ███████████████ 1s
     1s  Ready         ███████████████ 1s
`
	if got := out.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRunFails(t *testing.T) {
	api := fakeAPI(t)
	connect := []string{"--kubeconfig", file(t, "config", ""), "--server", api, "-n", "team"}
	message := func(part string) func(error) bool {
		return func(err error) bool { return strings.Contains(err.Error(), part) }
	}
	tests := []struct {
		name string
		args []string
		want func(error) bool
	}{
		{"without a pod", connect, message("expected a pod name")},
		{"with a flag it does not know", append(connect, "--nope", "web-0"), message("unknown flag: --nope")},
		{"with a kubeconfig that does not parse", []string{"--kubeconfig", file(t, "config", "{"), "web-0"}, message("error loading config file")},
		{"with a timeout that does not parse", append(connect, "--request-timeout", "soon", "web-0"), message("Invalid timeout value")},
		// client-go reads a CA only for an https server; it fails before calling it.
		{"with a CA that does not parse", append(connect, "--server", "https://127.0.0.1:1", "--certificate-authority", file(t, "ca.crt", "not a certificate"), "web-0"), message("unable to load root certificates")},
		{"on a pod that does not exist", append(connect, "nope-0"), apierrors.IsNotFound},
		{"on events it may not list", append(connect, "hidden-0"), apierrors.IsForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			err := run(tt.args, &out)
			if err == nil || !tt.want(err) {
				t.Errorf("got error %v", err)
			}
			if out.Len() > 0 {
				t.Errorf("printed a cascade anyway:\n%s", out.String())
			}
		})
	}
}
