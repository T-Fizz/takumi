package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	benchmark := &cobra.Command{
		Use:   "benchmark",
		Short: "Show how to run the offline benchmark checks",
		Args:  cobra.NoArgs,
		RunE:  benchmarkGuide,
	}
	benchmark.AddCommand(&cobra.Command{
		Use:   "iterate",
		Short: "Show the replacement for the old benchmark runner",
		Args:  cobra.NoArgs,
		RunE:  benchmarkGuide,
	})
	rootCmd.AddCommand(benchmark)
}

func benchmarkGuide(cmd *cobra.Command, args []string) error {
	return fmt.Errorf("host benchmark execution is retired. Run make benchmark-perf in the source checkout for offline checks. For a reviewed pilot see docs/dev/benchmarks.md")
}
