package main

import (
	"math"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var t0 = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)

func at(seconds int) metav1.Time {
	return metav1.NewTime(t0.Add(time.Duration(seconds) * time.Second))
}

func newPod(name string, initContainers, containers int, conditions ...corev1.PodCondition) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, CreationTimestamp: at(0)},
		Spec: corev1.PodSpec{
			InitContainers: make([]corev1.Container, initContainers),
			Containers:     make([]corev1.Container, containers),
		},
		Status: corev1.PodStatus{Conditions: conditions},
	}
}

func condition(kind corev1.PodConditionType, status corev1.ConditionStatus, seconds int) corev1.PodCondition {
	return corev1.PodCondition{Type: kind, Status: status, LastTransitionTime: at(seconds)}
}

func event(reason, fieldPath string, seconds int) corev1.Event {
	return corev1.Event{
		Reason:         reason,
		Type:           corev1.EventTypeNormal,
		FirstTimestamp: at(seconds),
		InvolvedObject: corev1.ObjectReference{FieldPath: fieldPath},
	}
}

func TestRender(t *testing.T) {
	const (
		app     = "spec.containers{app}"
		migrate = "spec.initContainers{migrate}"
		yes, no = corev1.ConditionTrue, corev1.ConditionFalse
	)
	scheduled := corev1.Event{Reason: "Scheduled", EventTime: metav1.NewMicroTime(t0.Add(400 * time.Millisecond))}
	backOff := event("BackOff", app, 5)
	backOff.Type, backOff.Message = corev1.EventTypeWarning, "Back-off restarting failed container app in pod api-0_default"

	tests := []struct {
		name   string
		pod    *corev1.Pod
		events []corev1.Event
		want   string
	}{{
		name: "ready, and nothing after it",
		// Conditions in the kubelet's order, not the cascade's.
		pod: newPod("web-0", 0, 1,
			condition(corev1.PodReadyToStartContainers, yes, 1),
			condition(corev1.PodInitialized, yes, 0),
			condition(corev1.PodReady, yes, 3),
			condition(corev1.ContainersReady, yes, 3),
			condition(corev1.PodScheduled, yes, 0),
		),
		events: []corev1.Event{
			scheduled,
			event("Pulling", app, 1),
			event("Pulled", app, 3),
			event("Created", app, 3),
			event("Started", app, 3),
			event("Killing", app, 9),
		},
		want: `web-0  ready in 3s
     0s  PodScheduled               ▏
     0s  Initialized                ▏
     0s  PodReadyToStartContainers  ██████████ 1s
     1s  Pulling                    ▏
     1s  Pulled                     ████████████████████ 2s
     3s  Created                    ▏
     3s  Started                    ▏
     3s  ContainersReady            ▏
     3s  Ready                      ▏
`,
	}, {
		name: "crash loop behind an init container",
		pod: newPod("api-0", 1, 1,
			condition(corev1.PodReadyToStartContainers, yes, 1),
			condition(corev1.PodInitialized, yes, 2),
			condition(corev1.PodReady, no, 0),
			condition(corev1.ContainersReady, no, 0),
			condition(corev1.PodScheduled, yes, 0),
		),
		events: []corev1.Event{
			event("Pulled", migrate, 1),
			event("Created", migrate, 1),
			event("Started", migrate, 2),
			event("Pulled", app, 2),
			event("Created", app, 2),
			event("Started", app, 2),
			backOff,
		},
		want: `api-0  not ready after 10s
     0s  PodScheduled               ▏
     0s  PodReadyToStartContainers  ███ 1s
     1s  Pulled migrate             ▏
     1s  Created migrate            ▏
     1s  Started migrate            ███ 1s
     2s  Initialized                ▏
     2s  Pulled app                 ▏
     2s  Created app                ▏
     2s  Started app                ▏
     2s  BackOff app                █████████ 3s  Back-off restarting failed container app in pod api-0_default
`,
	}, {
		name: "all in one second, behind a readiness gate",
		// The gate's controller adds its condition last, after Ready.
		pod: newPod("gate-0", 0, 1,
			condition(corev1.PodReadyToStartContainers, yes, 0),
			condition(corev1.PodInitialized, yes, 0),
			condition(corev1.PodReady, yes, 0),
			condition(corev1.ContainersReady, yes, 0),
			condition(corev1.PodScheduled, yes, 0),
			condition("example.com/load-balancer", yes, 0),
		),
		events: []corev1.Event{
			event("Pulled", app, 0),
			// An events.k8s.io event, with a time finer than the second: it
			// still belongs before Ready, which shares its second.
			{
				Reason:         "Started",
				EventTime:      metav1.NewMicroTime(t0.Add(700 * time.Millisecond)),
				InvolvedObject: corev1.ObjectReference{FieldPath: app},
			},
		},
		want: `gate-0  ready in 0s
     0s  PodScheduled               ▏
     0s  PodReadyToStartContainers  ▏
     0s  Initialized                ▏
     0s  Pulled                     ▏
     0s  Started                    ▏
     0s  ContainersReady            ▏
     0s  example.com/load-balancer  ▏
     0s  Ready                      ▏
`,
	}, {
		name: "a pull past ten minutes",
		pod: newPod("slow-0", 0, 1,
			condition(corev1.PodScheduled, yes, 0),
			condition(corev1.PodInitialized, yes, 0),
			condition(corev1.PodReadyToStartContainers, yes, 1),
			condition(corev1.ContainersReady, yes, 760),
			condition(corev1.PodReady, yes, 760),
		),
		events: []corev1.Event{
			event("Pulling", app, 1),
			event("Pulled", app, 750),
			event("Created", app, 750),
			event("Started", app, 750),
		},
		want: `slow-0  ready in 12m40s
      0s  PodScheduled               ▏
      0s  Initialized                ▏
      0s  PodReadyToStartContainers  ▏ 1s
      1s  Pulling                    ▏
      1s  Pulled                     █████████████████████████████ 12m29s
  12m30s  Created                    ▏
  12m30s  Started                    ▏
  12m30s  ContainersReady            ▏ 10s
  12m40s  Ready                      ▏
`,
	}, {
		name: "events using fallback timestamps, and undated entries skipped",
		pod: newPod("fallback-0", 0, 1,
			condition(corev1.PodScheduled, yes, 0),
			corev1.PodCondition{Type: corev1.PodReady, Status: yes},
		),
		events: []corev1.Event{
			{
				Reason:         "Pulling",
				LastTimestamp:  at(1),
				InvolvedObject: corev1.ObjectReference{FieldPath: app},
			},
			{
				ObjectMeta:     metav1.ObjectMeta{CreationTimestamp: at(2)},
				Reason:         "Pulled",
				InvolvedObject: corev1.ObjectReference{FieldPath: app},
			},
			{
				Reason:         "Undated",
				InvolvedObject: corev1.ObjectReference{FieldPath: app},
			},
		},
		want: `fallback-0  not ready after 10s
     0s  PodScheduled  ▏
     0s  Pulling       ███ 1s
     1s  Pulled        ███ 1s
`,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			render(&out, tt.pod, tt.events, t0.Add(10400*time.Millisecond))
			if got := out.String(); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestRenderKeepsEscapeSequencesFromTheTerminal(t *testing.T) {
	// Reason, container and message are all the event writer's to choose.
	e := event("Failed\x1b]0;title\x07\u202e", "spec.containers{app\x1b[2J\u200b}", 1)
	e.Type, e.Message = corev1.EventTypeWarning, "\x1b[31mred\x1b[0m\r\nand \u009b2J\u2028\u2029\u2066too"
	var out strings.Builder
	render(&out, newPod("web\x1b[2J-0", 0, 2), []corev1.Event{e}, t0.Add(2*time.Second))

	got := out.String()
	if strings.ContainsAny(got, "\x1b\x07\r\u009b\u200b\u2028\u2029\u202e\u2066") || strings.Count(got, "\n") != 2 {
		t.Errorf("non-printable characters reached the output: %q", got)
	}
	if !strings.Contains(got, "[31mred [0m  and  2J   too") {
		t.Errorf("the message's text is lost: %q", got)
	}
}

func TestRenderKeepsBarsWithinTheChart(t *testing.T) {
	// The API server, the scheduler, each kubelet and this machine each stamp
	// some of the times with their own clock, and whoever writes an event
	// chooses its time: a step may fall before the pod's creation or after
	// the end of the chart.
	scheduled := condition(corev1.PodScheduled, corev1.ConditionTrue, 0)
	tests := []struct {
		name   string
		pod    *corev1.Pod
		events []corev1.Event
		now    time.Time
	}{{
		name: "a node clock behind the control plane",
		pod: newPod("web-0", 0, 1, scheduled,
			condition(corev1.PodInitialized, corev1.ConditionTrue, -2),
			condition(corev1.PodReady, corev1.ConditionTrue, 1),
		),
		now: t0.Add(time.Minute),
	}, {
		name:   "a local clock behind the cluster",
		pod:    newPod("web-0", 0, 1, scheduled),
		events: []corev1.Event{event("Pulling", "spec.containers{app}", 3)},
		now:    t0.Add(time.Second),
	}, {
		name:   "an event dated a day ahead",
		pod:    newPod("web-0", 0, 1, scheduled),
		events: []corev1.Event{event("Pulling", "spec.containers{app}", 24*60*60)},
		now:    t0.Add(10 * time.Second),
	}, {
		name:   "an event dated ten years behind",
		pod:    newPod("web-0", 0, 1, scheduled),
		events: []corev1.Event{event("Pulling", "spec.containers{app}", -10*365*24*60*60)},
		now:    t0.Add(10 * time.Second),
	}, {
		name:   "an event dated ten years ahead",
		pod:    newPod("web-0", 0, 1, scheduled),
		events: []corev1.Event{event("Pulling", "spec.containers{app}", 10*365*24*60*60)},
		now:    t0.Add(10 * time.Second),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			render(&out, tt.pod, tt.events, tt.now)
			for line := range strings.Lines(out.String()) {
				if n := strings.Count(line, "█"); n > barWidth {
					t.Errorf("a bar of %d blocks, in a chart %d wide", n, barWidth)
				}
			}
		})
	}
}

func TestBarBlocksDoesNotOverflow(t *testing.T) {
	// barWidth * 10 years exceeds math.MaxInt64 nanoseconds.
	const tenYears = 10 * 365 * 24 * time.Hour
	tests := []struct {
		name        string
		took, total time.Duration
		want        int
	}{
		{"negative ten years", -tenYears, 10 * time.Second, 0},
		{"positive ten years over short startup", tenYears, 10 * time.Second, barWidth},
		{"half of twenty years", tenYears, 2 * tenYears, barWidth / 2},
		{"half of max even duration", (math.MaxInt64 - 1) / 2, math.MaxInt64 - 1, barWidth / 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := barBlocks(tt.took, tt.total); got != tt.want {
				t.Errorf("barBlocks(%v, %v) = %d, want %d", tt.took, tt.total, got, tt.want)
			}
		})
	}
}
