package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/randusr836/flac-mirror/internal/outputformat"
	"github.com/randusr836/flac-mirror/internal/profile"
)

// errUsage is returned by parseOptions when the command line is malformed
// and the problem has already been explained along with the usage text.
var errUsage = errors.New("invalid usage")

// options is the validated command line.
type options struct {
	source, dest string
	outputFormat outputformat.Format
	bitrate      string
	workers      int
	safeNames    bool
	dryRun       bool
	yes          bool
	showVersion  bool // if set, nothing else is validated

	// saved is the Destination's Profile as loaded, or the zero Profile if
	// it has none. Settings not given as flags were taken from it.
	saved profile.Profile
}

// needsFFmpeg reports whether running with these options requires ffmpeg.
func (o options) needsFFmpeg() bool { return o.outputFormat.Transcodes() }

// parseOptions parses and validates args (without the program name),
// filling in settings not given as flags from the destination's Profile, if
// it has one. The source may be left out if the Profile has it. Usage text
// is written to output. The error is flag.ErrHelp if help was asked for, or
// errUsage if the problem has already been written to output.
func parseOptions(args []string, output io.Writer) (options, error) {
	var opts options
	var formatName string

	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(output)
	fs.IntVar(&opts.workers, "j", runtime.NumCPU(), "number of files to process in parallel")
	fs.StringVar(&formatName, "output-format", outputformat.MP3.String(),
		"what every track becomes on the destination: "+strings.Join(outputformat.Names(), " or ")+" (flac copies tracks unchanged and doesn't need ffmpeg)")
	fs.StringVar(&opts.bitrate, "bitrate", "320k", "CBR bitrate when transcoding to MP3")
	fs.BoolVar(&opts.dryRun, "dry-run", false, "show what would change without touching any files")
	fs.BoolVar(&opts.yes, "y", false, "skip the confirmation prompt")
	fs.BoolVar(&opts.safeNames, "safe-names", false, "rewrite file/folder names on the destination to plain ASCII, for players (e.g. basic car stereos) that skip tracks with apostrophes, accents etc. in their names")
	fs.BoolVar(&opts.showVersion, "version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(output, "Usage: %s [flags] [<source-dir>] <dest-dir>\n\n", fs.Name())
		fmt.Fprintln(output, "Mirrors a FLAC library at <source-dir> onto <dest-dir>, as MP3s by default")
		fmt.Fprintln(output, "or as unchanged FLACs with -output-format flac, deleting anything on")
		fmt.Fprintln(output, "<dest-dir> with no corresponding source file.")
		fmt.Fprintln(output, "\nThe settings used are saved in "+profile.FileName+" on <dest-dir>, so later")
		fmt.Fprintln(output, "runs need only <dest-dir>. Flags given override the saved settings.")
		fmt.Fprintln(output, "\nFlags:")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, err
		}
		return options{}, errUsage // the flag package has printed the details
	}
	if opts.showVersion {
		return opts, nil
	}

	// Parsing stops at the first directory, so a flag after it would be
	// taken as a directory: "dest -dry-run" would sync dest into "-dry-run".
	for _, arg := range fs.Args() {
		if strings.HasPrefix(arg, "-") {
			fs.Usage()
			fmt.Fprintf(output, "\n%q looks like a flag: flags go before the directories\n", arg)
			return options{}, errUsage
		}
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		fs.Usage()
		return options{}, errUsage
	}
	opts.dest = fs.Arg(fs.NArg() - 1)

	var err error
	if opts.saved, _, err = profile.Load(opts.dest); err != nil {
		return options{}, err
	}

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["output-format"] && opts.saved.OutputFormat != "" {
		formatName = opts.saved.OutputFormat
	}
	if !set["bitrate"] && opts.saved.Bitrate != "" {
		opts.bitrate = opts.saved.Bitrate
	}
	if !set["safe-names"] {
		opts.safeNames = opts.saved.SafeNames
	}

	if opts.outputFormat, err = outputformat.Parse(formatName); err != nil {
		return options{}, err
	}
	if set["bitrate"] && !opts.outputFormat.Transcodes() {
		return options{}, fmt.Errorf("-bitrate only applies when transcoding, but with -output-format %s tracks are copied unchanged", opts.outputFormat)
	}

	if fs.NArg() == 2 {
		opts.source = fs.Arg(0)
		return opts, nil
	}
	if opts.saved.Source == "" {
		fs.Usage()
		fmt.Fprintf(output, "\n%s has no saved source, so give the source too: %s [flags] <source-dir> %s\n", opts.dest, fs.Name(), opts.dest)
		return options{}, errUsage
	}
	opts.source = opts.saved.Source
	if _, err := os.Stat(opts.source); err != nil {
		return options{}, fmt.Errorf("the saved source %q can't be found: give the source on the command line, e.g. %s <source-dir> %s", opts.source, fs.Name(), opts.dest)
	}
	return opts, nil
}
