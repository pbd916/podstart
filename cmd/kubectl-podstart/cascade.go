package main

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
)

// barWidth is the width, in characters, of the whole startup.
const barWidth = 30

// step is a condition the pod reached, or an event it went through.
type step struct {
	at      time.Time
	phase   int
	label   string
	message string
}

// Phases order the steps that share a second, which most of them do:
// Kubernetes records conditions and kubelet events to the second.
const (
	phaseScheduled = iota
	phasePod
	phaseInit
	phaseInitialized
	phaseContainers
	phaseContainersReady
	phaseReady
)

var conditionPhase = map[corev1.PodConditionType]int{
	corev1.PodScheduled:              phaseScheduled,
	corev1.PodReadyToStartContainers: phasePod,
	corev1.PodInitialized:            phaseInitialized,
	corev1.ContainersReady:           phaseContainersReady,
	corev1.PodReady:                  phaseReady,
}

// cascade puts the pod's true conditions and its events in the order they happened.
func cascade(pod *corev1.Pod, events []corev1.Event) []step {
	var steps []step
	for _, c := range pod.Status.Conditions {
		if c.Status != corev1.ConditionTrue {
			continue
		}
		phase, known := conditionPhase[c.Type]
		if !known {
			phase = phaseContainersReady // a readiness gate
		}
		steps = append(steps, step{at: c.LastTransitionTime.Time, phase: phase, label: string(c.Type)})
	}
	named := len(pod.Spec.InitContainers)+len(pod.Spec.Containers) > 1
	for _, e := range events {
		if e.Reason == "Scheduled" {
			continue // PodScheduled says it, and outlives the event
		}
		s := step{at: e.FirstTimestamp.Time, phase: phasePod, label: e.Reason}
		if s.at.IsZero() {
			s.at = e.EventTime.Truncate(time.Second) // to the second, as everything else
		}
		kind, container, found := strings.Cut(e.InvolvedObject.FieldPath, "{")
		switch kind {
		case "spec.initContainers":
			s.phase = phaseInit
		case "spec.containers":
			s.phase = phaseContainers
		}
		if found && named {
			s.label += " " + strings.TrimSuffix(container, "}")
		}
		if e.Type == corev1.EventTypeWarning {
			s.message = e.Message
		}
		steps = append(steps, s)
	}
	// Stable: the API lists events by name, which ends in their creation time in
	// nanoseconds, so events of the same second and phase keep their real order.
	slices.SortStableFunc(steps, func(a, b step) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.phase, b.phase))
	})
	return steps
}

// render writes the cascade, each step with the time it took since the one before.
func render(w io.Writer, pod *corev1.Pod, events []corev1.Event, now time.Time) {
	start := pod.CreationTimestamp.Time
	steps := cascade(pod, events)
	head, end := "not ready after", now.Truncate(time.Second)
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
			head, end = "ready in", c.LastTransitionTime.Time
			steps = slices.DeleteFunc(steps, func(s step) bool { return s.at.After(end) })
		}
	}
	total := max(end.Sub(start), 1)
	// The first column shows when each step but the last ended. Five characters
	// hold any time under ten minutes, so that most startups share one layout.
	width, clock := 0, 5
	for i, s := range steps {
		width = max(width, utf8.RuneCountInString(s.label))
		if i < len(steps)-1 {
			clock = max(clock, len(s.at.Sub(start).String()))
		}
	}

	fmt.Fprintf(w, "%s  %s %s\n", printable(pod.Name), head, end.Sub(start))
	prev := start
	for _, s := range steps {
		took := s.at.Sub(prev)
		// Several clocks stamp the steps, and an event's writer picks its time:
		// a step may come before the creation or after the end.
		bar := strings.Repeat("█", min(max(int(barWidth*took/total), 0), barWidth))
		if bar == "" {
			bar = "▏"
		}
		if took > 0 {
			bar += " " + took.String()
		}
		if s.message != "" {
			bar += "  " + printable(s.message)
		}
		fmt.Fprintf(w, "  %*s  %-*s  %s\n", clock, prev.Sub(start), width, printable(s.label), bar)
		prev = s.at
	}
}

// printable turns non-printable characters into spaces. Anyone who may create
// events in the namespace writes their text: escape sequences, bidirectional
// overrides, line separators and other format characters must not reach the
// terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}
