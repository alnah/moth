package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/supervisor"
	"github.com/alnah/skixx/internal/ytdlp"
)

// ErrUnknownCommand reports a command name that is not registered.
var ErrUnknownCommand = errors.New("unknown command")

const noDependenciesAnnotation = "skixx.no_dependencies"

type rootFlags struct {
	Output        outputFlags
	Terminal      terminalFlags
	Runtime       config.RuntimeConfig
	ConfigPath    string
	AppliedConfig config.FieldSet
	Verbose       bool
}

// terminalFlags holds the global terminal interaction flags shared by every
// command: --no-input disables prompts, and --yes records explicit consent for
// destructive or approval-gated actions.
type terminalFlags struct {
	NoInput bool
	Yes     bool
}

// errorDocument is the JSON failure document written to standard error.
// Hint and docs are omitted when the CLI has no guidance; warnings is always present.
type errorDocument struct {
	Type     string            `json:"type"`
	Error    errorDocumentBody `json:"error"`
	Warnings []string          `json:"warnings"`
}

type errorDocumentBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
	Docs    string `json:"docs,omitempty"`
}

type commandError struct {
	cause        error
	code         string
	message      string
	hint         string
	docs         string
	writeContext string
}

func (err *commandError) Error() string {
	return err.cause.Error()
}

func (err *commandError) Unwrap() error {
	return err.cause
}

type renderedCommandError struct {
	cause error
}

func (err renderedCommandError) Error() string {
	return err.cause.Error()
}

func (err renderedCommandError) Unwrap() error {
	return err.cause
}

// helpFlagValue records an explicit --help request. Root resolves the
// requested command path itself, so a mistyped path fails as an unknown
// command instead of printing root help. String always reports false because
// Cobra only reads it to decide whether to print help.
type helpFlagValue struct {
	requested bool
}

// String reports false so Cobra keeps executing root and lets root resolve the
// requested help path.
func (value *helpFlagValue) String() string { return "false" }

// Set records one --help value, accepting the bool forms pflag allows.
func (value *helpFlagValue) Set(raw string) error {
	requested, err := strconv.ParseBool(raw)
	if err != nil {
		return err
	}
	value.requested = requested
	return nil
}

// Type names the flag type so pflag renders --help as a bool flag.
func (value *helpFlagValue) Type() string { return "bool" }

// NewRootCommand builds the testable root CLI without exiting the process.
func NewRootCommand(deps Dependencies) *cobra.Command {
	options := newRootFlags()
	var versionFlag versionShortcut
	helpRequest := &helpFlagValue{}
	dependencyRuntime := newDefaultDependencyRuntime(options)
	catalog := NewCatalog()

	cmd := &cobra.Command{
		Use:               "skixx",
		Short:             "Skixx content discovery CLI",
		Args:              cobra.ArbitraryArgs,
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if helpRequest.requested {
				return nil
			}
			if versionFlag.active(cmd) {
				if err := versionFlag.validate(cmd, options.Output); err != nil {
					return renderCommandError(cmd, options.Output, err)
				}
				return nil
			}
			if err := loadConfigBeforeExecution(cmd, options); err != nil {
				return renderCommandError(cmd, options.Output, err)
			}
			if err := validateGlobalLimits(options); err != nil {
				return renderCommandError(cmd, options.Output, err)
			}
			if err := validateOutputTargets(cmd, options.Output, catalog); err != nil {
				return renderCommandError(cmd, options.Output, err)
			}
			if !commandSkipsDependencies(cmd) {
				dependencyRuntime.fill(&deps)
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if helpRequest.requested {
				return renderRequestedHelp(cmd, args)
			}
			if versionFlag.active(cmd) {
				return renderVersion(cmd, options.Output)
			}
			if len(args) > 0 {
				return unknownCommandHelp(cmd, args)
			}
			if err := validateStandaloneOutputTargets(cmd); err != nil {
				return err
			}
			if err := cmd.Help(); err != nil {
				return fmt.Errorf("show root help: %w", err)
			}
			return nil
		},
	}

	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return renderCommandError(cmd, options.Output, newCommandError(
			codeInvalidArguments,
			err.Error(),
			err,
			"write command parse error",
		))
	})

	cmd.Flags().VarP(helpRequest, "help", "h", "help for skixx")
	cmd.Flags().Lookup("help").NoOptDefVal = "true"

	flags := cmd.PersistentFlags()
	limitOptions := &options.Runtime.Limits
	addBoolFlag(flags, &options.Output.Pretty, prettyFlagSpec)
	flags.DurationVar(&limitOptions.Timeout, "timeout", limitOptions.Timeout, timeoutFlagUsage)
	flags.IntVar(&limitOptions.Limit, limitFlagName, limitOptions.Limit, limitFlagUsage())
	flags.Int64Var(&limitOptions.MaxBytes, "max-bytes", limitOptions.MaxBytes, maxBytesFlagUsage)
	flags.StringVar(&options.Output.OutputPath, "output", "", "output JSON document path")
	flags.StringVar(&options.Output.OutputFile, artifactFlagName(ArtifactFile), "", artifactFlagDescription(ArtifactFile))
	flags.StringVar(
		&options.Output.OutputDir, artifactFlagName(ArtifactDirectory), "", artifactFlagDescription(ArtifactDirectory),
	)
	addBoolFlag(flags, &options.Terminal.NoInput, noInputFlagSpec)
	addBoolFlag(flags, &options.Terminal.Yes, yesFlagSpec)
	flags.StringVar(&options.ConfigPath, "config", "", "config file path; run skixx help config for the file format")
	flags.BoolVar(&options.Verbose, "verbose", false, "enable verbose logs")
	flags.IntVar(&limitOptions.Retries, "retries", limitOptions.Retries, retriesFlagUsage)
	flags.DurationVar(&limitOptions.RetryBase, "retry-base", limitOptions.RetryBase, retryBaseFlagUsage)
	flags.DurationVar(&limitOptions.RetryMax, "retry-max", limitOptions.RetryMax, retryMaxFlagUsage)
	versionFlag.register(cmd)

	addSearchCommands(cmd, options, &deps, catalog)
	addAudioCommands(cmd, options, &deps, catalog)
	addPDFCommands(cmd, options, &deps, catalog)
	addToolsCommands(cmd, options, &deps, catalog)
	addVersionCommand(cmd, options, catalog)
	addBrowserCommand(cmd, options, &deps, catalog)
	addDaemonCommand(cmd, options, catalog)
	addYouTubeCommand(cmd, options, &deps, catalog)
	addPodcastCommand(cmd, options, &deps, catalog)
	addEgressProxyCommand(cmd)
	schemaCmd := newSchemaCommand(catalog)
	// Attach the spec during root wiring so a standalone schema command lists only the catalog it was given.
	attachCommandSpec(catalog, schemaCmd, newCLISchemaCommandSpec())
	cmd.AddCommand(schemaCmd)
	installHelp(cmd, catalog)
	renderCommandErrors(cmd, &options.Output, dependencyRuntime.closeDependencies)
	instrumentCommandLogging(cmd, options)
	mustValidateCatalog(catalog, cmd)

	return cmd
}

func newRootFlags() *rootFlags {
	return &rootFlags{
		Runtime: config.RuntimeConfig{
			BrowserIsolation: string(browser.IsolationContainer),
			BrowserImage:     browser.DefaultBrowserImage,
			Limits:           limits.DefaultOptions(),
		},
	}
}

// newCommandGroup builds a command group that prints help without a subcommand
// and rejects unknown subcommands as unknown commands.
func newCommandGroup(use string, short string) *cobra.Command {
	group := &cobra.Command{Use: use, Short: short}
	group.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		return unknownCommandHelp(cmd, args)
	}
	return group
}

func newUnknownCommandError(commandName string) error {
	return newCommandError(
		codeUnknownCommand,
		fmt.Sprintf("unknown command: %s", commandName),
		fmt.Errorf("%w: %s", ErrUnknownCommand, commandName),
		"write unknown command error",
	)
}

func newInvalidArgumentsError(cause error) error {
	return newCommandError(codeInvalidArguments, cause.Error(), cause, "write command error")
}

func newConfigLoadError(path string, cause error) error {
	return newCommandError(
		codeInvalidArguments,
		fmt.Sprintf("load config %q: %v", path, cause),
		cause,
		"write config error",
	)
}

func loadConfigBeforeExecution(cmd *cobra.Command, options *rootFlags) error {
	if options.ConfigPath == "" {
		return nil
	}

	fileConfig, err := config.LoadFile(options.ConfigPath)
	if err != nil {
		return newConfigLoadError(options.ConfigPath, err)
	}
	applyConfigSettings(cmd.Root(), options, fileConfig)
	return nil
}

func applyConfigSettings(root *cobra.Command, options *rootFlags, fileConfig config.FileConfig) {
	merged, applied := config.MergeFileConfig(options.Runtime, fileConfig, changedPersistentConfigFields(root))
	options.Runtime = merged
	options.AppliedConfig = applied
}

func changedPersistentConfigFields(root *cobra.Command) config.FieldSet {
	return config.FieldSet{
		Timeout:   persistentFlagChanged(root, "timeout"),
		Limit:     persistentFlagChanged(root, limitFlagName),
		MaxBytes:  persistentFlagChanged(root, "max-bytes"),
		Retries:   persistentFlagChanged(root, "retries"),
		RetryBase: persistentFlagChanged(root, "retry-base"),
		RetryMax:  persistentFlagChanged(root, "retry-max"),
	}
}

func persistentFlagChanged(root *cobra.Command, name string) bool {
	flag := root.PersistentFlags().Lookup(name)
	return flag != nil && flag.Changed
}

func commandSkipsDependencies(cmd *cobra.Command) bool {
	return cmd.Annotations[noDependenciesAnnotation] == "true"
}

// markWithoutDependencies marks command as independent from configuration and runtime dependencies.
// Its pre-run shadows inherited hooks so the command stays side-effect free
// while still rejecting artifact flags it cannot honor.
func markWithoutDependencies(command *cobra.Command) {
	annotateCommand(command, noDependenciesAnnotation, "true")
	command.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		err := validateStandaloneOutputTargets(cmd)
		if err != nil {
			return renderCommandError(cmd, outputFlagsFromCommand(cmd), err)
		}
		return nil
	}
}

func newCommandError(code string, message string, cause error, writeContext string) error {
	hint, docs := commandErrorGuidance(code)
	return &commandError{
		cause:        cause,
		code:         code,
		message:      message,
		hint:         hint,
		docs:         docs,
		writeContext: writeContext,
	}
}

// newCommandErrorWithHint builds a command error whose hint depends on the
// failing value, keeping the code default docs.
func newCommandErrorWithHint(code string, message string, cause error, hint string, writeContext string) error {
	_, docs := commandErrorGuidance(code)
	return &commandError{
		cause:        cause,
		code:         code,
		message:      message,
		hint:         hint,
		docs:         docs,
		writeContext: writeContext,
	}
}

// commandErrorGuidance returns the hint and docs for a command error code, or
// empty strings when the code carries no guidance.
func commandErrorGuidance(code string) (string, string) {
	switch code {
	case codeInvalidArguments:
		return `run "skixx --help" to review command usage`, "skixx help"
	case codeUnknownCommand:
		return `run "skixx --help" to list available commands`, "skixx help"
	case codeApprovalRequired:
		return "rerun with --yes to approve the destructive action", "skixx help"
	case codePolicyDenied:
		return "review browser.mode and browser.approval_hosts, then rerun with " +
			"--yes when the mode requires approval", "skixx help browser"
	case codeBrowserStateUnavailable:
		return `run "skixx browser session start" to launch the persistent browser`, "skixx help browser session start"
	case codeBrowserIsolationUnavailable:
		return supervisor.BrowserIsolationHint, "skixx help config"
	case codeEgressBlocked:
		return "verify the URL and the allowed egress destinations, then retry", "skixx help web fetch"
	case codePageLimit:
		return `close a page with "skixx browser page close <page-id>", then retry`, "skixx help browser page close"
	case codeRateLimited:
		return "retry later: the upstream provider is throttling requests", "skixx help youtube subtitles"
	case codeCommandFailed:
		return "rerun with --verbose to inspect the cause and failing step", "skixx help"
	default:
		return "", ""
	}
}

func renderCommandErrors(command *cobra.Command, output *outputFlags, cleanup func() error) {
	if command.RunE != nil {
		run := command.RunE
		command.RunE = func(cmd *cobra.Command, args []string) error {
			runErr := run(cmd, args)
			cleanupErr := cleanup()
			if runErr != nil {
				return renderCommandError(cmd, *output, errors.Join(runErr, cleanupErr))
			}
			return nil
		}
	}

	for _, child := range command.Commands() {
		renderCommandErrors(child, output, cleanup)
	}
}

// instrumentCommandLogging wraps command execution with debug traces when
// --verbose is set. Traces go to the command error stream, so stdout keeps the
// JSON contract and a quiet run writes nothing. Each run emits exactly one
// started trace and one finished trace: the pre-run wrapper traces only a
// failure raised before the command body, which the run wrapper never observes,
// and leaves a successful run to the run wrapper. Duration is measured from the
// start of the pre-run.
func instrumentCommandLogging(command *cobra.Command, options *rootFlags) {
	if command.PersistentPreRunE != nil {
		preRun := command.PersistentPreRunE
		command.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
			started := time.Now()
			preRunErr := preRun(cmd, args)
			if preRunErr != nil {
				logVerboseStarted(cmd, options)
				logVerboseFinished(cmd, options, started, preRunErr)
			}
			return preRunErr
		}
	}

	if command.RunE != nil {
		run := command.RunE
		command.RunE = func(cmd *cobra.Command, args []string) error {
			logVerboseStarted(cmd, options)
			started := time.Now()
			runErr := run(cmd, args)
			logVerboseFinished(cmd, options, started, runErr)
			return runErr
		}
	}

	for _, child := range command.Commands() {
		instrumentCommandLogging(child, options)
	}
}

// logVerboseStarted writes one started trace for cmd when verbose is set.
func logVerboseStarted(cmd *cobra.Command, options *rootFlags) {
	newVerboseLogger(options.Verbose, cmd.ErrOrStderr()).
		Debug("command started", "command", cmd.CommandPath())
}

// logVerboseFinished writes one finished trace with the command, exit code,
// duration, and, on failure, the failure attributes. A nil command context
// falls back to context.Background, so the trace is always emitted.
func logVerboseFinished(cmd *cobra.Command, options *rootFlags, started time.Time, err error) {
	attributes := []slog.Attr{
		slog.String("command", cmd.CommandPath()),
		slog.Int("exit_code", ExitCode(err)),
		slog.Duration("duration", time.Since(started)),
	}
	if err != nil {
		attributes = append(attributes, verboseFailureAttrs(cmd, err)...)
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	newVerboseLogger(options.Verbose, cmd.ErrOrStderr()).
		LogAttrs(ctx, slog.LevelDebug, "command finished", attributes...)
}

// verboseFailureAttrs describes one failure for a verbose finished trace, with
// the provider first, then the cause, step, and failure metadata.
func verboseFailureAttrs(cmd *cobra.Command, err error) []slog.Attr {
	failure := verboseErrorAttrs(err)
	provider := commandProvider(cmd.CommandPath())
	if provider == "" {
		return failure
	}

	attributes := make([]slog.Attr, 0, len(failure)+1)
	attributes = append(attributes, slog.String("provider", provider))
	return append(attributes, failure...)
}

// newVerboseLogger returns a text debug logger writing to writer, or a logger
// that discards every record when verbose is false. Logging never touches
// stdout and never changes the bytes a quiet run writes to stderr.
func newVerboseLogger(verbose bool, writer io.Writer) *slog.Logger {
	if !verbose {
		return slog.New(slog.DiscardHandler)
	}
	return slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// renderCommandError writes one JSON error document to standard error and
// marks err as rendered, so a wrapped handler does not write it twice.
func renderCommandError(cmd *cobra.Command, output outputFlags, err error) error {
	if _, ok := errors.AsType[renderedCommandError](err); ok {
		return err
	}

	code, message, hint, docs, writeContext := commandErrorFields(err)
	document := errorDocument{
		Type: "error",
		Error: errorDocumentBody{
			Code:    code,
			Message: message,
			Hint:    hint,
			Docs:    docs,
		},
		Warnings: []string{},
	}
	if writeErr := writeJSON(cmd.ErrOrStderr(), output.Pretty, document); writeErr != nil {
		return fmt.Errorf("%s: %w", writeContext, writeErr)
	}

	return renderedCommandError{cause: err}
}

// commandErrorMappings maps sentinel errors to their stable error document code.
var commandErrorMappings = []struct {
	err          error
	code         string
	writeContext string
}{
	{
		err:          egress.ErrBlockedDestination,
		code:         codeEgressBlocked,
		writeContext: "write egress error",
	},
	{
		err:          httpdownload.ErrFileTooLarge,
		code:         codeFileTooLarge,
		writeContext: "write download error",
	},
	{
		err:          browser.ErrBrowserStateUnavailable,
		code:         codeBrowserStateUnavailable,
		writeContext: "write browser state error",
	},
	{
		err:          browser.ErrBrowserStateCorrupt,
		code:         codeBrowserStateCorrupt,
		writeContext: "write browser state error",
	},
	{
		err:          browser.ErrBrowserLifecycleCorrupt,
		code:         codeBrowserLifecycleCorrupt,
		writeContext: "write browser lifecycle error",
	},
	{
		err:          browser.ErrBrowserLifecycleUnsupported,
		code:         codeBrowserLifecycleUnsupported,
		writeContext: "write browser lifecycle error",
	},
	{
		err:          browser.ErrSelectorNotFound,
		code:         codeSelectorNotFound,
		writeContext: "write selector error",
	},
	{
		err:          browser.ErrElementNotInteractive,
		code:         codeElementNotInteractive,
		writeContext: "write interaction error",
	},
	{
		err:          browser.ErrDownloadTimeout,
		code:         codeDownloadTimeout,
		writeContext: "write download timeout error",
	},
	{
		err:          browser.ErrPageNotFound,
		code:         codePageNotFound,
		writeContext: "write page not found error",
	},
	{
		err:          browser.ErrPageLimit,
		code:         codePageLimit,
		writeContext: "write page limit error",
	},
	{
		err:          ytdlp.ErrFileTooLarge,
		code:         codeFileTooLarge,
		writeContext: "write yt-dlp error",
	},
	{
		err:          ytdlp.ErrFormatUnavailable,
		code:         codeFormatUnavailable,
		writeContext: "write yt-dlp error",
	},
	{
		err:          ytdlp.ErrVideoUnavailable,
		code:         codeVideoUnavailable,
		writeContext: "write yt-dlp error",
	},
	{
		err:          ytdlp.ErrRateLimited,
		code:         codeRateLimited,
		writeContext: "write yt-dlp error",
	},
	{
		err:          ytdlp.ErrSubtitlesMissing,
		code:         codeSubtitlesMissing,
		writeContext: "write yt-dlp error",
	},
}

func commandErrorFields(err error) (string, string, string, string, string) {
	if commandErr, ok := errors.AsType[*commandError](err); ok {
		return commandErr.code, commandErr.message, commandErr.hint, commandErr.docs, commandErr.writeContext
	}
	if code, label, ok := daemonErrorMapping(err); ok {
		hint, docs := commandErrorGuidance(code)
		return code, dedupeSentinelLabel(err.Error(), label), hint, docs, "write daemon error"
	}
	for _, mapping := range commandErrorMappings {
		if !errors.Is(err, mapping.err) {
			continue
		}
		hint, docs := commandErrorGuidance(mapping.code)
		return mapping.code, dedupeSentinelLabel(err.Error(), mapping.err.Error()), hint, docs, mapping.writeContext
	}

	hint, docs := commandErrorGuidance(codeCommandFailed)
	return codeCommandFailed, err.Error(), hint, docs, "write command error"
}

// writeJSON encodes one JSON value followed by a newline, indented when pretty is set.
func writeJSON(writer io.Writer, pretty bool, value any) error {
	encoder := json.NewEncoder(writer)
	if pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("encode JSON: %w", err)
	}
	return nil
}
