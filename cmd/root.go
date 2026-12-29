package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dalryan/ip-enrich/internal/output"
	"github.com/dalryan/ip-enrich/internal/provider"
	_ "github.com/dalryan/ip-enrich/internal/providers"
	"github.com/dalryan/ip-enrich/internal/version"
	"github.com/spf13/cobra"
)

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

type scanOptions struct {
	format    string
	providers []string
	timeout   int
}

func newRootCmd(transport http.RoundTripper) *cobra.Command {
	// The scan context owns the deadline for all provider requests.
	client := &http.Client{Transport: transport}
	executor := provider.NewExecutor(provider.WithHTTPClient(client))
	var opts scanOptions
	root := &cobra.Command{
		Use:     "ip-enrich [ip]",
		Version: version.String(),
		Short:   "Aggregates threat intelligence for an IP address",
		Long: `A high-performance aggregator for IP threat intelligence.

Examples:
  ip-enrich 1.1.1.1
  ip-enrich 1.1.1.1 -p shodan,greynoise
  ip-enrich -o json 8.8.8.8`,

		Args:         usageArgs(cobra.ExactArgs(1)),
		SilenceUsage: true,

		RunE: func(cmd *cobra.Command, args []string) error {
			ip := args[0]

			addr, err := netip.ParseAddr(ip)
			if err != nil || addr.Zone() != "" {
				return usageError{fmt.Errorf("'%s' is not a valid IP address", ip)}
			}
			addr = addr.Unmap()
			if addr.IsPrivate() {
				return usageError{errors.New("cannot look up private IP addresses")}
			}
			if cgnatPrefix.Contains(addr) {
				return usageError{errors.New("cannot look up shared CGNAT addresses")}
			}

			if cmd.Flags().Changed("providers") && len(opts.providers) == 0 {
				return usageError{errors.New("--providers requires at least one provider ID")}
			}
			if unknown := provider.Validate(opts.providers); len(unknown) > 0 {
				cmd.PrintErrf("Warning: unknown providers ignored: %v\n", unknown)
			}

			return opts.run(cmd.Context(), ip, executor, cmd.OutOrStdout())
		},
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{err}
	})
	root.PersistentFlags().StringSliceVarP(&opts.providers, "providers", "p", []string{}, "Comma-separated list of providers")
	root.PersistentFlags().StringVarP(&opts.format, "output", "o", "pretty", "Output format: json, pretty")
	root.PersistentFlags().IntVarP(&opts.timeout, "timeout", "t", 10, "Scan timeout in seconds")
	root.AddCommand(newListCmd())
	return root
}

// usageError distinguishes invalid input from runtime failures.
type usageError struct{ error }

func usageArgs(validate cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := validate(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}

// ExitCode maps command errors to the process status used by scripts.
func ExitCode(err error) int {
	var usage usageError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, context.Canceled):
		return 130
	case errors.As(err, &usage):
		return 2
	default:
		return 1
	}
}

// Execute runs the root command or a subcommand.
func Execute() error {
	return newRootCmd(http.DefaultTransport).Execute()
}

func (opts scanOptions) run(ctx context.Context, ip string, executor *provider.Executor, w io.Writer) error {
	providers := provider.Filter(opts.providers)
	if len(providers) == 0 {
		return usageError{errors.New("no providers matched request")}
	}
	if opts.timeout <= 0 {
		return usageError{errors.New("timeout must be positive")}
	}
	formatter, err := output.GetFormatter(opts.format, w)
	if err != nil {
		return usageError{err}
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(opts.timeout)*time.Second)
	defer cancel()

	results := executor.Execute(ctx, ip, providers)

	report := output.NewReport(ip, time.Now().UTC().Format(time.RFC3339), results)

	// Preserve the report even when the process will exit unsuccessfully.
	if err := formatter.Format(report); err != nil {
		return err
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	for _, result := range results {
		// An expected no-match is a completed lookup, even with HTTP 404.
		if result.Outcome != provider.OutcomeError {
			return nil
		}
	}
	return errors.New("all provider lookups failed")
}
