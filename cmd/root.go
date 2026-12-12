package cmd

import (
	"fmt"
	"os"

	"github.com/carpick/hackathon-2026-12-12/internal/config"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "alert-engine",
	Short: "Hackathon alert engine",
	// `go run . serve` / `go run . migrate` read ./.env like `make dev` does.
	// Variables already set in the environment take precedence.
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return config.LoadDotEnv(".env")
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
