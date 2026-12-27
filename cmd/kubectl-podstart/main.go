// Command kubectl-podstart shows a pod's startup cascade: each step between
// its creation and the moment it was ready, and how long it took.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/pflag"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		// The API server, or a webhook behind it, writes part of some errors.
		fmt.Fprintln(os.Stderr, "error:", printable(err.Error()))
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	overrides := &clientcmd.ConfigOverrides{}
	// ContinueOnError: a flag it does not know is an error like any other, as
	// in kubectl, and help that was asked for goes to stdout.
	flags := pflag.NewFlagSet("kubectl podstart", pflag.ContinueOnError)
	flags.SetOutput(stdout)
	flags.Usage = func() {
		fmt.Fprintln(stdout, "Usage: kubectl podstart POD [flags]")
		flags.PrintDefaults()
	}
	flags.StringVar(&rules.ExplicitPath, "kubeconfig", "", "Path to the kubeconfig file to use for CLI requests.")
	// The same flags as kubectl's own: -n, --context, --as, --request-timeout...
	clientcmd.BindOverrideFlags(overrides, flags, clientcmd.RecommendedConfigOverrideFlags(""))
	if err := flags.Parse(args); errors.Is(err, pflag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("expected a pod name, e.g. kubectl podstart openbao-0")
	}

	config := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)
	namespace, _, err := config.Namespace()
	if err != nil {
		return err
	}
	rest, err := config.ClientConfig()
	if err != nil {
		return err
	}
	client, err := kubernetes.NewForConfig(rest)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pod, err := client.CoreV1().Pods(namespace).Get(ctx, flags.Arg(0), metav1.GetOptions{})
	if err != nil {
		return err
	}
	// By UID, not name: a StatefulSet's new pod reuses the old one's name.
	events, err := client.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: fields.OneTermEqualSelector("involvedObject.uid", string(pod.UID)).String(),
	})
	if err != nil {
		return err
	}
	render(stdout, pod, events.Items, time.Now())
	return nil
}
