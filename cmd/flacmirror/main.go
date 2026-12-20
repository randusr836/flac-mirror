// Command flacmirror mirrors a FLAC music library onto a destination
// (e.g. an SD card), as MP3s by default or as unchanged FLACs, working in
// parallel and keeping the destination an exact mirror of the source.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"
	"github.com/mattn/go-isatty"

	"github.com/randusr836/flac-mirror/internal/engine"
	"github.com/randusr836/flac-mirror/internal/ffmpegutil"
	"github.com/randusr836/flac-mirror/internal/library"
	"github.com/randusr836/flac-mirror/internal/profile"
	"github.com/randusr836/flac-mirror/internal/tui"
)

// version is set at build time via -ldflags "-X main.version=...", e.g. by
// goreleaser from the release tag. Builds that don't set it (e.g. go install)
// fall back to the module version recorded in the binary's build info.
var version = "dev"

func init() {
	if version != "dev" {
		return
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = info.Main.Version
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	opts, err := parseOptions(os.Args[1:], os.Stderr)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return nil
	case errors.Is(err, errUsage):
		os.Exit(2)
	case err != nil:
		return err
	}

	if opts.showVersion {
		fmt.Println("flacmirror " + version)
		return nil
	}

	if sel := opts.saved.Selection; sel != nil && len(sel.Playlists) > 0 {
		// Until Playlists in a Selection are applied (#42), they would be
		// left off the destination without a word.
		return fmt.Errorf("the selection in %s chooses playlists, which this version of flacmirror doesn't support yet: remove them to sync the chosen albums", profile.Path(opts.dest))
	}

	if opts.needsFFmpeg() {
		if err := ffmpegutil.Check(); err != nil {
			fmt.Fprintln(os.Stderr, ffmpegutil.InstallInstructions())
			return err
		}
	}

	if info, err := os.Stat(opts.source); err != nil || !info.IsDir() {
		return fmt.Errorf("source %q is not a directory", opts.source)
	}

	stdoutIsTerminal := isatty.IsTerminal(os.Stdout.Fd())
	width, _, _ := term.GetSize(os.Stdout.Fd())
	printBanner(os.Stdout, stdoutIsTerminal, width, version, lipgloss.DefaultRenderer())

	fmt.Println("Scanning library...")
	plan, err := library.Build(opts.source, opts.dest, opts.outputFormat, opts.safeNames, opts.saved.Selection)
	if err != nil {
		return fmt.Errorf("building plan: %w", err)
	}

	printMissingAlbums(plan.MissingAlbums, opts.dest)
	printSummary(plan)

	if len(plan.ToTranscode)+len(plan.ToCopy)+len(plan.ToDelete) == 0 {
		fmt.Println("Already up to date.")
		// The destination may be read-only (e.g. a locked SD card), which
		// shouldn't fail a run that has nothing to write.
		if err := saveProfile(opts, os.Stdout); err != nil {
			fmt.Printf("Warning: %v\n", err)
		}
		return nil
	}

	spaceErr := checkSpace(plan, opts)

	if opts.dryRun {
		if spaceErr != nil {
			fmt.Printf("Warning: %v\n", spaceErr)
		}
		fmt.Println("\nDry run, no files were changed.")
		return nil
	}

	if err := library.CheckWritable(opts.dest); err != nil {
		return err
	}

	if spaceErr != nil {
		return spaceErr
	}

	if !opts.yes && len(plan.ToDelete) > 0 {
		if !confirm(fmt.Sprintf("This will permanently delete %d file(s) from %s. Continue? [y/N] ", len(plan.ToDelete), opts.dest)) {
			fmt.Println("Aborted.")
			return nil
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	events := make(chan engine.Event)
	go engine.Run(ctx, plan, engine.Options{
		Workers:      opts.workers,
		Bitrate:      opts.bitrate,
		DestRoot:     opts.dest,
		OutputFormat: opts.outputFormat,
		SafeNames:    opts.safeNames,
	}, events)

	var errCount int
	if stdoutIsTerminal {
		errCount, err = runWithTUI(events, cancel, opts.workers)
		if err != nil {
			return err
		}
	} else {
		errCount = runPlain(events)
		if ctx.Err() != nil {
			return errors.New("interrupted before the sync finished")
		}
	}

	// Saved only once the sync has run its course, so settings tried and
	// then interrupted (say, a wrong source) don't become the saved ones.
	// Failures of single files don't make the settings wrong.
	if ctx.Err() == nil {
		if err := saveProfile(opts, os.Stdout); err != nil {
			return err
		}
	}

	if errCount > 0 {
		return fmt.Errorf("%d file(s) failed", errCount)
	}
	return nil
}

// printMissingAlbums warns about chosen Albums that are no longer in the
// source. They stay in the selection, so that one renamed by mistake never
// disappears from the destination unnoticed.
func printMissingAlbums(missing []string, dest string) {
	if len(missing) == 0 {
		return
	}
	fmt.Printf("Warning: %d chosen album(s) not found in the source, so not on the destination (renamed or deleted?). They stay chosen until removed from %s:\n", len(missing), profile.Path(dest))
	for _, album := range missing {
		fmt.Printf("  %s\n", album)
	}
}

func printSummary(plan library.Plan) {
	fmt.Printf("%d to transcode, %d to copy, %d up to date, %d to delete\n",
		len(plan.ToTranscode), len(plan.ToCopy), len(plan.UpToDate), len(plan.ToDelete))
}

func confirm(prompt string) bool {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	line, _ := reader.ReadString('\n')
	switch line {
	case "y\n", "Y\n", "y\r\n", "Y\r\n":
		return true
	default:
		return false
	}
}

func runWithTUI(events chan engine.Event, cancel context.CancelFunc, workers int) (int, error) {
	p := tui.New(events, cancel, workers)
	final, err := p.Run()
	if err != nil {
		return 0, fmt.Errorf("running TUI: %w", err)
	}
	return final.(tui.Model).ErrCount(), nil
}

func runPlain(events chan engine.Event) int {
	errCount := 0
	for ev := range events {
		switch ev.Type {
		case engine.EventJobDone:
			if ev.Err != nil {
				errCount++
				fmt.Printf("FAILED  %s: %v\n", ev.Item.RelPath, ev.Err)
			} else {
				fmt.Printf("done    %s\n", ev.Item.RelPath)
			}
		case engine.EventDeleteDone:
			fmt.Printf("deleted %s\n", ev.Path)
		case engine.EventAllDone:
			fmt.Println("All done.")
		}
	}
	return errCount
}
