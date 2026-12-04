// Package cli implements the netdoctor command-line interface.
package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/checks"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/fix"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/model"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/report"
	"github.com/Salarvand-Education/Salarvand-NetDoctor/internal/runner"
)

var Version = "0.1.0"

type Options struct {
	Args       []string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Runner     runner.Runner
	Now        func() time.Time
	BackupRoot string
}

func (o Options) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now().UTC()
}

func Execute(ctx context.Context, options Options) int {
	if options.Stdout == nil {
		options.Stdout = os.Stdout
	}
	if options.Stderr == nil {
		options.Stderr = os.Stderr
	}
	if options.Stdin == nil {
		options.Stdin = os.Stdin
	}
	if options.Runner == nil {
		options.Runner = runner.OS{}
	}
	args := options.Args
	command := "check"
	if len(args) > 0 {
		switch args[0] {
		case "help", "--help", "-h":
			printHelp(options.Stdout)
			return 0
		case "version", "--version":
			fmt.Fprintf(options.Stdout, "netdoctor %s\n", Version)
			return 0
		}
		if !strings.HasPrefix(args[0], "-") {
			command = args[0]
			args = args[1:]
		}
	}
	switch command {
	case "check":
		return runCheckCommand(ctx, options, args)
	case "fix":
		return runFixCommand(ctx, options, args)
	case "rollback":
		return runRollbackCommand(ctx, options, args)
	case "list-fixes":
		return runListFixes(options, args)
	default:
		fmt.Fprintf(options.Stderr, "Unknown command %q. Run 'netdoctor help'.\n", command)
		return 1
	}
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `Salarvand NetDoctor - safe VPN/Linux diagnostics

Usage:
  netdoctor check [flags]       Run read-only diagnostics (default)
  netdoctor fix [flags]         Apply safe fixes for detected issues
  netdoctor rollback [id]       Roll back the latest or selected backup
  netdoctor list-fixes          List available remediations
  netdoctor version             Show version

Check flags:
  --lang en|fa                  Output language (default en)
  --json                        Emit JSON instead of text
  --output FILE                 Also write the report to FILE
  --no-color                    Disable ANSI colors
  --show-identifiers            Show IP addresses and hostnames (redacted by default)
  --fix                         Apply available safe fixes after confirmation
  --yes                         Apply fixes without prompting (requires root)
  --timeout DURATION            Per-network-check timeout (default 4s)

Fix flags:
  --only id,id                  Restrict fixes (bbr, time-sync, ssh-firewall)
  --yes                         Apply without prompting

Reports redact IP addresses and hostnames by default. Review a report before
sharing it, especially when --show-identifiers is used.
`)
}

func languageFlag(fs *flag.FlagSet) *string {
	return fs.String("lang", "en", "output language")
}

func message(lang, en, fa string) string {
	if lang == "fa" {
		return fa
	}
	return en
}

func validateLanguage(lang string) error {
	if lang != "en" && lang != "fa" {
		return fmt.Errorf("unsupported language %q (use en or fa)", lang)
	}
	return nil
}

func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func safeRun(ctx context.Context, env *checks.Env, definition checks.Definition) (check model.Check) {
	defer func() {
		if recovered := recover(); recovered != nil {
			check = model.Check{
				ID:      definition.ID,
				Title:   model.Text{EN: definition.ID, FA: definition.ID},
				Status:  model.Fail,
				Summary: model.Text{EN: "The check crashed and was isolated.", FA: "این بررسی با خطا متوقف و از بقیه جدا شد."},
				Details: []string{fmt.Sprintf("panic: %v", recovered)},
			}
		}
	}()
	return definition.Run(ctx, env)
}

func collectReport(ctx context.Context, options Options, lang string, timeout time.Duration, showIdentifiers bool) model.Report {
	env := &checks.Env{
		Runner:          options.Runner,
		Lang:            lang,
		Timeout:         timeout,
		ShowIdentifiers: showIdentifiers,
		Now:             options.now,
	}
	result := model.Report{
		Tool:      "salarvand-netdoctor",
		Version:   Version,
		Timestamp: options.now(),
		Language:  lang,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	for _, definition := range checks.All() {
		result.Checks = append(result.Checks, safeRun(ctx, env, definition))
	}
	result.Finalize()
	return result
}

func renderReport(options Options, result model.Report, lang string, jsonOutput, showIdentifiers, color bool) ([]byte, error) {
	if jsonOutput {
		return report.JSON(result, showIdentifiers)
	}
	return []byte(report.Text(result, report.Options{
		Language:        lang,
		Color:           color,
		ShowIdentifiers: showIdentifiers,
	})), nil
}

func applyFixes(ctx context.Context, options Options, lang string, timeout time.Duration, assumeYes bool, ids []string, output io.Writer) int {
	env := &fix.Env{
		Runner:     options.Runner,
		Lang:       lang,
		Timeout:    timeout,
		AssumeYes:  assumeYes,
		Input:      options.Stdin,
		Output:     output,
		BackupRoot: options.BackupRoot,
		Now:        options.now,
	}
	manifest, err := fix.Apply(ctx, env, ids)
	if err != nil {
		fmt.Fprintf(options.Stderr, "%s: %v\n", message(lang, "Fix failed", "اعمال اصلاح ناموفق بود"), err)
		return 1
	}
	if manifest == nil {
		fmt.Fprintln(output, message(lang, "No changes were needed or selected.", "تغییری لازم نبود یا موردی انتخاب نشد."))
		return 0
	}
	fmt.Fprintf(output, "%s: %s\n", message(lang, "Backup created", "نسخه پشتیبان ساخته شد"), manifest.Directory)
	fmt.Fprintf(output, "%s: sudo netdoctor rollback %s\n", message(lang, "Rollback command", "دستور بازگشت"), manifest.ID)
	return 0
}

func runCheckCommand(ctx context.Context, options Options, args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(options.Stderr)
	lang := languageFlag(fs)
	jsonOutput := fs.Bool("json", false, "JSON output")
	output := fs.String("output", "", "output file")
	noColor := fs.Bool("no-color", false, "disable color")
	showIdentifiers := fs.Bool("show-identifiers", false, "show network identifiers")
	fixAfter := fs.Bool("fix", false, "apply safe fixes")
	yes := fs.Bool("yes", false, "apply fixes without prompting")
	timeout := fs.Duration("timeout", 4*time.Second, "network timeout")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if err := validateLanguage(*lang); err != nil {
		fmt.Fprintln(options.Stderr, err)
		return 1
	}
	if *fixAfter {
		// Run once to discover issues, apply the selected fixes, then run again
		// so the displayed report reflects the final state.
		initial := collectReport(ctx, options, *lang, *timeout, *showIdentifiers)
		ids := initial.FixIDs()
		if len(ids) > 0 {
			progress := options.Stdout
			if *jsonOutput {
				progress = options.Stderr
			}
			if code := applyFixes(ctx, options, *lang, *timeout, *yes, ids, progress); code != 0 {
				return code
			}
		}
	}
	result := collectReport(ctx, options, *lang, *timeout, *showIdentifiers)
	color := !*noColor && isTerminal(options.Stdout)
	content, err := renderReport(options, result, *lang, *jsonOutput, *showIdentifiers, color)
	if err != nil {
		fmt.Fprintf(options.Stderr, "Could not render report: %v\n", err)
		return 1
	}
	if *output != "" {
		fileContent, err := renderReport(options, result, *lang, *jsonOutput, *showIdentifiers, false)
		if err != nil {
			fmt.Fprintf(options.Stderr, "Could not render file report: %v\n", err)
			return 1
		}
		if err := os.WriteFile(*output, fileContent, 0o644); err != nil {
			fmt.Fprintf(options.Stderr, "Could not write %s: %v\n", *output, err)
			return 1
		}
		fmt.Fprintf(options.Stderr, "Report written to %s\n", *output)
	}
	_, _ = options.Stdout.Write(content)
	if result.Count(model.Fail) > 0 {
		return 2
	}
	return 0
}

func runFixCommand(ctx context.Context, options Options, args []string) int {
	fs := flag.NewFlagSet("fix", flag.ContinueOnError)
	fs.SetOutput(options.Stderr)
	lang := languageFlag(fs)
	yes := fs.Bool("yes", false, "apply without prompting")
	only := fs.String("only", "", "comma-separated fix IDs")
	timeout := fs.Duration("timeout", 10*time.Second, "command timeout")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if err := validateLanguage(*lang); err != nil {
		fmt.Fprintln(options.Stderr, err)
		return 1
	}
	ids := []string{}
	if *only != "" {
		for _, id := range strings.Split(*only, ",") {
			if id = strings.TrimSpace(id); id != "" {
				ids = append(ids, id)
			}
		}
	} else {
		result := collectReport(ctx, options, *lang, *timeout, false)
		ids = result.FixIDs()
	}
	if len(ids) == 0 {
		fmt.Fprintln(options.Stdout, message(*lang, "No safe fixes are currently needed.", "در حال حاضر اصلاح ایمن لازم نیست."))
		return 0
	}
	return applyFixes(ctx, options, *lang, *timeout, *yes, ids, options.Stdout)
}

func runRollbackCommand(ctx context.Context, options Options, args []string) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	fs.SetOutput(options.Stderr)
	lang := languageFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if err := validateLanguage(*lang); err != nil {
		fmt.Fprintln(options.Stderr, err)
		return 1
	}
	id := ""
	if fs.NArg() > 0 {
		id = fs.Arg(0)
	}
	env := &fix.Env{
		Runner:     options.Runner,
		Lang:       *lang,
		Timeout:    10 * time.Second,
		Output:     options.Stdout,
		BackupRoot: options.BackupRoot,
		Now:        options.now,
	}
	manifest, err := fix.Rollback(ctx, env, id)
	if err != nil {
		fmt.Fprintf(options.Stderr, "%s: %v\n", message(*lang, "Rollback failed", "بازگشت تغییرات ناموفق بود"), err)
		return 1
	}
	fmt.Fprintf(options.Stdout, "%s: %s (%d)", message(*lang, "Rolled back backup", "نسخه پشتیبان بازیابی شد"), manifest.ID, len(manifest.Actions))
	fmt.Fprintln(options.Stdout)
	return 0
}

func runListFixes(options Options, args []string) int {
	fs := flag.NewFlagSet("list-fixes", flag.ContinueOnError)
	fs.SetOutput(options.Stderr)
	lang := languageFlag(fs)
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if err := validateLanguage(*lang); err != nil {
		fmt.Fprintln(options.Stderr, err)
		return 1
	}
	definitions := fix.Definitions()
	for _, id := range fix.AvailableIDs() {
		fmt.Fprintf(options.Stdout, "%s\t%s\n", id, definitions[id].Title.String(*lang))
	}
	return 0
}
