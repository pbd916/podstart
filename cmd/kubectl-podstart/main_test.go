package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// fakeAPI serves two pods in the namespace team. The events of web-0 can be
// listed by its UID; listing them any other way, or listing those of
// hidden-0, is forbidden.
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
