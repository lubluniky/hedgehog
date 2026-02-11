package cmd

import (
	"fmt"
	"os"

	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

var (
	cfgFile string
	verbose bool
	noColor bool
)

var rootCmd = &cobra.Command{
	Use:   "hedgehog",
	Short: "Remote AI Agent Orchestrator",
	Long:  ui.Banner(),
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, ui.Error.Render("Error: "+err.Error()))
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default $HOME/.hedgehog/config.toml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "disable color output")

	rootCmd.SetUsageFunc(styledUsage)
	rootCmd.SetHelpFunc(styledHelp)
}

func initConfig() {
	if noColor {
		lipgloss.SetColorProfile(termenv.Ascii)
	}

	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
	} else {
		home, err := os.UserHomeDir()
		if err == nil {
			viper.AddConfigPath(home + "/.hedgehog")
		}
		viper.SetConfigName("config")
		viper.SetConfigType("toml")
	}

	viper.AutomaticEnv()
	_ = viper.ReadInConfig()
}

func styledHelp(cmd *cobra.Command, args []string) {
	fmt.Println(ui.Banner())
	fmt.Println()
	_ = styledUsage(cmd)
}

func styledUsage(cmd *cobra.Command) error {
	headerStyle := lipgloss.NewStyle().
		Foreground(ui.PrimaryColor).
		Bold(true)

	cmdStyle := lipgloss.NewStyle().
		Foreground(ui.SecondaryColor)

	flagStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#93C5FD"))

	descStyle := ui.Muted

	fmt.Println(headerStyle.Render("USAGE"))
	fmt.Printf("  %s %s\n\n",
		cmdStyle.Render(cmd.UseLine()),
		descStyle.Render("[flags]"),
	)

	if cmd.HasAvailableSubCommands() {
		fmt.Println(headerStyle.Render("COMMANDS"))
		for _, c := range cmd.Commands() {
			if c.Hidden {
				continue
			}
			name := cmdStyle.Render(fmt.Sprintf("  %-14s", c.Name()))
			desc := descStyle.Render(c.Short)
			fmt.Printf("%s %s\n", name, desc)
		}
		fmt.Println()
	}

	if cmd.HasAvailableLocalFlags() {
		fmt.Println(headerStyle.Render("FLAGS"))
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			shorthand := ""
			if f.Shorthand != "" {
				shorthand = "-" + f.Shorthand + ", "
			}
			flag := flagStyle.Render(fmt.Sprintf("  %s--%s", shorthand, f.Name))
			desc := descStyle.Render(f.Usage)
			fmt.Printf("%-30s  %s\n", flag, desc)
		})
		fmt.Println()
	}

	if cmd.HasAvailableInheritedFlags() {
		fmt.Println(headerStyle.Render("GLOBAL FLAGS"))
		cmd.InheritedFlags().VisitAll(func(f *pflag.Flag) {
			shorthand := ""
			if f.Shorthand != "" {
				shorthand = "-" + f.Shorthand + ", "
			}
			flag := flagStyle.Render(fmt.Sprintf("  %s--%s", shorthand, f.Name))
			desc := descStyle.Render(f.Usage)
			fmt.Printf("%-30s  %s\n", flag, desc)
		})
		fmt.Println()
	}

	return nil
}
