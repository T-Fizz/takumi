package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	benchmark := &cobra.Command{
		Use:   "benchmark",
		Short: "Explain the offline benchmark checks and manual pilot",
		Args:  cobra.NoArgs,
		RunE:  benchmarkGuide,
	}
	benchmark.AddCommand(&cobra.Command{
		Use:   "iterate",
		Short: "Explain the migration from the retired iterative benchmark",
		Args:  cobra.NoArgs,
		RunE:  benchmarkGuide,
	})
	rootCmd.AddCommand(benchmark)
}

func benchmarkGuide(cmd *cobra.Command, args []string) error {
	return fmt.Errorf("host benchmark execution is retired. Run make benchmark-perf in the source checkout for offline checks. For a reviewed pilot see docs/dev/benchmarks.md")
}
