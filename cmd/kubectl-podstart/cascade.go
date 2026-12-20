package main

import (
	"cmp"
	"fmt"
	"io"
	"math/bits"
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
		if c.Status != corev1.ConditionTrue || c.LastTransitionTime.IsZero() {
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
		at := eventTime(e)
		if at.IsZero() {
			continue // an undated event would sit in year 0001
		}
		s := step{at: at, phase: phasePod, label: e.Reason}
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

// eventTime picks the event's earliest recorded time, down to the second.
// Legacy core/v1 events set FirstTimestamp (or only LastTimestamp),
// events.k8s.io events set EventTime, and the API server stamps CreationTimestamp.
func eventTime(e corev1.Event) time.Time {
	switch {
	case !e.FirstTimestamp.IsZero():
		return e.FirstTimestamp.Time
	case !e.EventTime.IsZero():
		return e.EventTime.Truncate(time.Second) // to the second, as everything else
	case !e.LastTimestamp.IsZero():
		return e.LastTimestamp.Time
	default:
		return e.CreationTimestamp.Time
	}
}

// render writes the cascade, each step with the time it took since the one before.
func render(w io.Writer, pod *corev1.Pod, events []corev1.Event, now time.Time) {
	start := pod.CreationTimestamp.Time
	steps := cascade(pod, events)
	head, end := "not ready after", now.Truncate(time.Second)
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue && !c.LastTransitionTime.IsZero() {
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
		bar := strings.Repeat("█", barBlocks(took, total))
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

// barBlocks scales took against total to [0, barWidth]. Several clocks stamp
// the steps, and an event's writer picks its time: comparing before
// multiplying and using 128-bit arithmetic avoids time.Duration overflow when
// a step is years off.
func barBlocks(took, total time.Duration) int {
	if took <= 0 {
		return 0
	}
	if took >= total {
		return barWidth
	}
	hi, lo := bits.Mul64(barWidth, uint64(took))
	q, _ := bits.Div64(hi, lo, uint64(total))
	return int(q)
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
