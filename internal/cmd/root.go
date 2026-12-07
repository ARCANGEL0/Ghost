package cmd

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/fang/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/charmtone"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
	"github.com/swadhinbiswas/ghost/internal/app"
	"github.com/swadhinbiswas/ghost/internal/config"
	"github.com/swadhinbiswas/ghost/internal/db"
	"github.com/swadhinbiswas/ghost/internal/event"
	"github.com/swadhinbiswas/ghost/internal/projects"
	"github.com/swadhinbiswas/ghost/internal/session"
	"github.com/swadhinbiswas/ghost/internal/ui/common"
	ui "github.com/swadhinbiswas/ghost/internal/ui/model"
	"github.com/swadhinbiswas/ghost/internal/version"
)

func init() {
	rootCmd.PersistentFlags().StringP("cwd", "c", "", "Current working directory")
	rootCmd.PersistentFlags().StringP("data-dir", "D", "", "Custom Ghost data directory")
	rootCmd.PersistentFlags().BoolP("debug", "d", false, "Debug")
	rootCmd.Flags().BoolP("help", "h", false, "Help")
	rootCmd.Flags().BoolP("yolo", "y", false, "Automatically accept all permissions (dangerous mode)")
	rootCmd.Flags().Bool("api", false, "Run the headless HTTP API instead of the terminal UI")
	rootCmd.Flags().String("bind", "127.0.0.1", "IP address for the API listener when using --api")
	rootCmd.Flags().Int("port", 49375, "Port for the API listener when using --api")
	rootCmd.Flags().String("token", "", "Bearer token for the API when using --api")
	rootCmd.Flags().StringP("session", "s", "", "Continue a previous session by ID")
	rootCmd.Flags().BoolP("continue", "C", false, "Continue the most recent session")
	rootCmd.MarkFlagsMutuallyExclusive("session", "continue")

	rootCmd.AddCommand(
		runCmd,
		resumeCmd,
		dirsCmd,
		projectsCmd,
		updateProvidersCmd,
		logsCmd,
		schemaCmd,
		loginCmd,
		statsCmd,
		sessionCmd,
	)
}

var rootCmd = &cobra.Command{
	Use:   "ghost",
	Short: "A terminal-first AI assistant for software development",
	Long:  "A glamorous, terminal-first AI assistant for software development and adjacent tasks",
	Example: `
# Run in interactive mode
Ghost

# Run the headless API
Ghost --api

# Run non-interactively
Ghost run "Guess my 5 favorite Pokémon"

# Run a non-interactively with pipes and redirection
cat README.md | Ghost run "make this more glamorous" > GLAMOROUS_README.md

# Run with debug logging in a specific directory
Ghost --debug --cwd /path/to/project

# Run in yolo mode (auto-accept all permissions; use with care)
Ghost --yolo

# Run with custom data directory
Ghost --data-dir /path/to/custom/.ghost

# Continue a previous session
Ghost --session {session-id}

# Resume a session by hash or title
Ghost resume a1b2c3d4e5f6

# Continue the most recent session
Ghost --continue
  `,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, _ := cmd.Flags().GetBool("api")
		if api {
			return runServe(cmd)
		}
		sessionID, _ := cmd.Flags().GetString("session")
		continueLast, _ := cmd.Flags().GetBool("continue")
		return runInteractive(cmd, sessionID, continueLast)
	},
}

// runInteractive launches the terminal UI, optionally resuming an existing
// session, and prints a farewell with resume instructions when it exits.
func runInteractive(cmd *cobra.Command, sessionID string, continueLast bool) error {
	application, err := setupAppWithProgressBar(cmd)
	if err != nil {
		return err
	}
	defer application.Shutdown()

	// Resolve session ID if provided (UUID, hash, hash prefix, or title).
	if sessionID != "" {
		sess, err := resolveSessionID(cmd.Context(), application.Sessions, sessionID)
		if err != nil {
			return err
		}
		sessionID = sess.ID
	}

	event.AppInitialized()

	// Set up the TUI.
	var env uv.Environ = os.Environ()

	com := common.DefaultCommon(application)
	model := ui.New(com, sessionID, continueLast)

	program := tea.NewProgram(
		model,
		tea.WithEnvironment(env),
		tea.WithContext(cmd.Context()),
		tea.WithFilter(ui.MouseEventFilter), // Filter mouse events based on focus state
	)
	go application.Subscribe(program)

	if _, err := program.Run(); err != nil {
		event.Error(err)
		slog.Error("TUI run error", "error", err)
		return errors.New("Ghost crashed. If metrics are enabled, we were notified about it. If you'd like to report it, please copy the stacktrace above and open an issue at https://github.com/swadhinbiswas/ghost/issues/new?template=bug.yml") //nolint:staticcheck
	}

	printGoodbye(model.SessionID(), model.SessionTitle())
	return nil
}

// printGoodbye prints a farewell message with instructions for resuming the
// session that was just closed.
func printGoodbye(sessionID, sessionTitle string) {
	byeStyle := lipgloss.NewStyle().Foreground(charmtone.Dolly).Bold(true)
	labelStyle := lipgloss.NewStyle().Foreground(charmtone.Damson)
	cmdStyle := lipgloss.NewStyle().Foreground(charmtone.Malibu).Bold(true)

	if sessionID == "" {
		fmt.Fprintf(os.Stdout, "\n%s Thanks for using Ghost.\n", byeStyle.Render("Bye!"))
		return
	}

	hash := session.HashID(sessionID)
	if len(hash) > 12 {
		hash = hash[:12]
	}

	title := strings.ReplaceAll(strings.TrimSpace(sessionTitle), "\n", " ")
	var titleLine string
	if title != "" {
		titleLine = "  " + labelStyle.Render("("+ansi.Truncate(title, 60, "…")+")")
	}

	fmt.Fprintf(os.Stdout, "\n%s Thanks for using Ghost.\n\n", byeStyle.Render("Bye!"))
	fmt.Fprintf(os.Stdout, "%s\n", labelStyle.Render("Resume this session anytime with:"))
	fmt.Fprintf(os.Stdout, "  %s%s\n\n", cmdStyle.Render("ghost resume "+hash), titleLine)
}

var resumeCmd = &cobra.Command{
	Use:     "resume <session-id-or-name>",
	Aliases: []string{"r"},
	Short:   "Resume a previous session by ID or name",
	Long:    "Resume a previous session. The identifier can be a session UUID, hash, hash prefix, or the session title.",
	Args:    cobra.ExactArgs(1),
	Example: `
# Resume by short session hash
Ghost resume a1b2c3d4e5f6

# Resume by session title
Ghost resume "Fix login redirect loop"
`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInteractive(cmd, args[0], false)
	},
}

var heartbit = lipgloss.NewStyle().Foreground(charmtone.Dolly).SetString(`
    ▄▄▄▄▄▄▄▄    ▄▄▄▄▄▄▄▄
  ███████████  ███████████
████████████████████████████
████████████████████████████
██████████▀██████▀██████████
██████████ ██████ ██████████
▀▀██████▄████▄▄████▄██████▀▀
  ████████████████████████
    ████████████████████
       ▀▀██████████▀▀
           ▀▀▀▀▀▀
`)

// copied from cobra:
const defaultVersionTemplate = `{{with .DisplayName}}{{printf "%s " .}}{{end}}{{printf "version %s" .Version}}
`

func Execute() {
	// NOTE: very hacky: we create a colorprofile writer with STDOUT, then make
	// it forward to a bytes.Buffer, write the colored heartbit to it, and then
	// finally prepend it in the version template.
	// Unfortunately cobra doesn't give us a way to set a function to handle
	// printing the version, and PreRunE runs after the version is already
	// handled, so that doesn't work either.
	// This is the only way I could find that works relatively well.
	if term.IsTerminal(os.Stdout.Fd()) {
		var b bytes.Buffer
		w := colorprofile.NewWriter(os.Stdout, os.Environ())
		w.Forward = &b
		_, _ = w.WriteString(heartbit.String())
		rootCmd.SetVersionTemplate(b.String() + "\n" + defaultVersionTemplate)
	}
	if err := fang.Execute(
		context.Background(),
		rootCmd,
		fang.WithVersion(version.Version),
		fang.WithNotifySignal(os.Interrupt, os.Kill),
	); err != nil {
		os.Exit(1)
	}
}

// supportsProgressBar tries to determine whether the current terminal supports
// progress bars by looking into environment variables.
func supportsProgressBar() bool {
	if !term.IsTerminal(os.Stderr.Fd()) {
		return false
	}
	termProg := os.Getenv("TERM_PROGRAM")
	_, isWindowsTerminal := os.LookupEnv("WT_SESSION")

	return isWindowsTerminal || strings.Contains(strings.ToLower(termProg), "ghostty")
}

func setupAppWithProgressBar(cmd *cobra.Command) (*app.App, error) {
	app, err := setupApp(cmd)
	if err != nil {
		return nil, err
	}

	// Check if progress bar is enabled in config (defaults to true if nil)
	progressEnabled := app.Config().Options.Progress == nil || *app.Config().Options.Progress
	if progressEnabled && supportsProgressBar() {
		_, _ = fmt.Fprintf(os.Stderr, ansi.SetIndeterminateProgressBar)
		defer func() { _, _ = fmt.Fprintf(os.Stderr, ansi.ResetProgressBar) }()
	}

	return app, nil
}

// setupApp handles the common setup logic for both interactive and non-interactive modes.
// It returns the app instance, config, cleanup function, and any error.
func setupApp(cmd *cobra.Command) (*app.App, error) {
	debug, _ := cmd.Flags().GetBool("debug")
	yolo, _ := cmd.Flags().GetBool("yolo")
	dataDir, _ := cmd.Flags().GetString("data-dir")
	ctx := cmd.Context()

	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return nil, err
	}

	store, err := config.Init(cwd, dataDir, debug)
	if err != nil {
		return nil, err
	}

	cfg := store.Config()
	if cfg.Permissions == nil {
		cfg.Permissions = &config.Permissions{}
	}
	cfg.Permissions.SkipRequests = yolo

	if err := createDotGhostDir(cfg.Options.DataDirectory); err != nil {
		return nil, err
	}

	// Register this project in the centralized projects list.
	if err := projects.Register(cwd, cfg.Options.DataDirectory); err != nil {
		slog.Warn("Failed to register project", "error", err)
		// Non-fatal: continue even if registration fails
	}

	// Connect to DB; this will also run migrations.
	conn, err := db.Connect(ctx, cfg.Options.DataDirectory)
	if err != nil {
		return nil, err
	}

	appInstance, err := app.New(ctx, conn, store)
	if err != nil {
		slog.Error("Failed to create app instance", "error", err)
		return nil, err
	}

	// Kick off the background OpenCode Zen model refresh after startup.
	// Non-blocking: runs in its own goroutine and honors
	// Options.DisableProviderAutoUpdate / GHOST_DISABLE_PROVIDER_AUTO_UPDATE.
	config.RefreshDynamicProvidersInBackground(cfg.Options.DisableProviderAutoUpdate, cfg)

	if shouldEnableMetrics(cfg) {
		event.Init()
	}

	return appInstance, nil
}

func shouldEnableMetrics(cfg *config.Config) bool {
	if v, _ := strconv.ParseBool(os.Getenv("GHOST_DISABLE_METRICS")); v {
		return false
	}
	if v, _ := strconv.ParseBool(os.Getenv("DO_NOT_TRACK")); v {
		return false
	}
	if cfg.Options.DisableMetrics {
		return false
	}
	return true
}

func MaybePrependStdin(prompt string) (string, error) {
	if term.IsTerminal(os.Stdin.Fd()) {
		return prompt, nil
	}
	fi, err := os.Stdin.Stat()
	if err != nil {
		return prompt, err
	}
	// Check if stdin is a named pipe ( | ) or regular file ( < ).
	if fi.Mode()&os.ModeNamedPipe == 0 && !fi.Mode().IsRegular() {
		return prompt, nil
	}
	bts, err := io.ReadAll(os.Stdin)
	if err != nil {
		return prompt, err
	}
	return string(bts) + "\n\n" + prompt, nil
}

func ResolveCwd(cmd *cobra.Command) (string, error) {
	cwd, _ := cmd.Flags().GetString("cwd")
	if cwd != "" {
		err := os.Chdir(cwd)
		if err != nil {
			return "", fmt.Errorf("failed to change directory: %v", err)
		}
		return cwd, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get current working directory: %v", err)
	}
	return cwd, nil
}

func createDotGhostDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create data directory: %q %w", dir, err)
	}

	gitIgnorePath := filepath.Join(dir, ".gitignore")
	content, err := os.ReadFile(gitIgnorePath)

	// create or update if old version
	if os.IsNotExist(err) || string(content) == oldGitIgnore {
		if err := os.WriteFile(gitIgnorePath, []byte(defaultGitIgnore), 0o644); err != nil {
			return fmt.Errorf("failed to create .gitignore file: %q %w", gitIgnorePath, err)
		}
	}

	return nil
}

//go:embed gitignore/old
var oldGitIgnore string

//go:embed gitignore/default
var defaultGitIgnore string
