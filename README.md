# flac-mirror

[![tests](https://github.com/randusr836/flac-mirror/actions/workflows/test.yml/badge.svg)](https://github.com/randusr836/flac-mirror/actions/workflows/test.yml)

A CLI tool that mirrors a FLAC music library onto a destination (e.g. an SD
card), either as MP3s (the default, 320kbps) or as unchanged FLACs. It
works in parallel across CPU cores and shows live progress with an ETA in a
terminal UI.

The destination is kept as an exact mirror of the source: anything removed
or renamed on the source is deleted from the destination too.

## Demo
https://github.com/user-attachments/assets/11cb5058-59fc-4cee-9e90-50a791796a82

## Features

- Transcodes `.flac` → `.mp3` (320kbps CBR by default) via `ffmpeg`,
  preserving tags
- Or, for players that support FLAC, copies tracks unchanged
  (`-output-format flac`), with no need for `ffmpeg`
- Parallel transcoding and copying across all CPU cores (configurable)
- Mirrors a `Artist/Album/Track` folder structure
- Optionally (`-safe-names`) rewrites file and folder names on the
  destination to plain ASCII (`Don't Stop.flac` → `Dont Stop.mp3`,
  `Beyoncé` → `Beyonce`) for basic players that may skip
  such tracks. Tags are left untouched, so the player still shows the
  original titles
- Rewrites `.m3u`/`.m3u8` playlists so they point at the tracks on the
  destination
- Copies cover art (`cover`/`folder`/`front`/`albumart`, `.jpg`/`.jpeg`/`.png`)
- Skips files that are already up to date — only changed/new files are
  reprocessed on repeat runs
- Full mirror: deletes anything on the destination with no corresponding
  source file, and prunes any directories left empty
- Live TUI with a progress bar, ETA, and in-flight file list (falls back
  to plain log lines if output isn't a terminal, e.g. when redirected)

## Requirements

- [Go](https://go.dev/) 1.26+ (only to build it from source — not needed if you download a release binary)
- [ffmpeg](https://ffmpeg.org/) on your `PATH` (only for MP3 output — not
  needed with `-output-format flac`)

### Installing ffmpeg

**macOS** (Homebrew):
```sh
brew install ffmpeg
```

**Windows** (winget or Chocolatey):
```sh
winget install ffmpeg
# or
choco install ffmpeg
```
Alternatively, download a static build from
[ffmpeg.org/download.html](https://ffmpeg.org/download.html) and add its
`bin\` folder to your `PATH`.

**Linux:**
```sh
sudo apt install ffmpeg        # Debian/Ubuntu
sudo dnf install ffmpeg        # Fedora
sudo pacman -S ffmpeg          # Arch
```

If `ffmpeg` is needed but isn't found, flac-mirror prints the relevant instructions for
your OS and exits.

## Installing

Download the archive for your platform from the
[releases page](https://github.com/randusr836/flac-mirror/releases),
extract it, and run the `flacmirror` binary (`flacmirror.exe` on Windows)
directly — it has no runtime dependencies besides `ffmpeg`,
and that only for MP3 output.

### Installing with Go

If you have Go installed, you can build and install the latest release in
one step:

```sh
go install github.com/randusr836/flac-mirror/cmd/flacmirror@latest
```

This puts the `flacmirror` binary in `$(go env GOBIN)` if that's set,
otherwise in `$(go env GOPATH)/bin` (usually `~/go/bin`). Whichever it is
needs to be on your `PATH`.

### Building from source

```sh
go build -o flacmirror ./cmd/flacmirror
```

## Usage

```sh
./flacmirror [flags] [<source-dir>] <dest-dir>
```

**Example:**
```sh
./flacmirror /Volumes/MusicHDD/FLAC /Volumes/SDCARD/Music
```

On first run this transcodes (or copies) everything. On later runs, only new or
changed files are processed, and anything removed from the source is
deleted from the destination.

### Saved settings

Each destination remembers the settings it was synced with, in a small
hidden file, `.flac-mirror.json`, at its root. After the first run you need
only give the destination:

```sh
./flacmirror -output-format flac /Volumes/MusicHDD/FLAC /Volumes/PLAYER/Music
./flacmirror /Volumes/PLAYER/Music    # same source, FLAC output again
```

The file saves the source folder, `-output-format`, `-bitrate` and
`-safe-names`, so each card or player can have its own. It travels with the
destination, so it works from any computer and wherever the card is mounted.
Flags you give override the saved settings and are saved in their place, except
with `-dry-run`, which never changes them. The file is plain JSON you can edit
by hand. If it can't be read, flac-mirror stops without changing it. The
mirror never deletes it.

If the saved source folder doesn't exist, for example on another computer,
give the source on the command line again and it will be saved.

### Choosing albums and playlists

By default a destination mirrors the whole library. To put only some albums
and playlists on it, list them under `selection` in its `.flac-mirror.json`,
as paths relative to the source folder:

```json
  "selection": {
    "albums": [
      "Pink Floyd/The Wall",
      "Radiohead/OK Computer"
    ],
    "playlists": [
      "Mixes/Road Trip.m3u"
    ]
  }
```

The destination then mirrors just those albums, with their cover art, and
anything else on it is deleted. An album is any folder holding tracks, with
disc folders such as `CD1` or `Disc 2` counting as part of the album above
them. Use `"."` for tracks directly in the source folder. Albums you add to
your library later aren't put on the destination until you choose them.

A chosen playlist brings just the tracks it lists, not their whole albums.
Playlists you don't choose are left off the destination.

If a chosen album or playlist is renamed or deleted in the library, every run
warns about it, and its old copy is removed from the destination. It stays in the list
until you take it out, so check for a renamed album and add its new name.
If nothing chosen can be found, flac-mirror refuses to run rather
than empty the destination, since the source is probably the wrong folder.
Cover art in a folder of its own, such as `Scans`, goes with the album above
it.

### Flags

| Flag        | Default        | Description                                        |
|-------------|----------------|-----------------------------------------------------|
| `-output-format` | `mp3`     | What every track becomes on the destination: `mp3` or `flac` (see below) |
| `-j`        | number of CPUs | Number of files to transcode or copy in parallel    |
| `-bitrate`  | `320k`         | MP3 CBR bitrate passed to ffmpeg. An error with `-output-format flac` |
| `-dry-run`  | `false`        | Show what would change without touching any files   |
| `-y`        | `false`        | Skip the confirmation prompt before deleting files  |
| `-safe-names` | `false`      | Rewrite file/folder names on the destination to plain ASCII (see below) |

### Expected library layout

flac-mirror expects a layout like:

```
FLAC/
├── Artist One/
│   └── Album A/
│       ├── 01 Track One.flac
│       ├── 02 Track Two.flac
│       ├── Album A.m3u
│       └── cover.jpg
└── Artist Two/
    └── Album B/
        └── 01 Solo.flac
```

It recurses through any depth of subfolders, so this layout isn't strictly
required — it just finds every `.flac`, `.m3u`/`.m3u8`, and cover-art file
and mirrors each one to the same relative path on the destination (with
`.flac` replaced by `.mp3`, unless the output format is `flac`).

### FLAC output and `-output-format`

If your player supports FLAC, `-output-format flac` copies every track byte
for byte instead of transcoding it, so audio, tags and embedded artwork are
exactly what's in your library. Everything else works the same way, and
`ffmpeg` doesn't need to be installed.

```sh
./flacmirror -output-format flac /Volumes/MusicHDD/FLAC /Volumes/SDCARD/Music
```

Use the same setting on every run for a given destination. Changing it
deletes every track there and replaces it in the new format, after the usual
summary and confirmation prompt. FLAC tracks can take up several times more
space than MP3s; see [Free space](#free-space).

### Car stereos and `-safe-names`

Some basic players, such as many stock car stereos, can't read tracks
whose file or folder names contain apostrophes, accented letters or other
punctuation: the track shows up greyed out and is skipped. `-safe-names`
rewrites every name on the destination to plain ASCII letters, digits,
spaces and `-_.,()&+`. Accents are transliterated (`é` → `e`, `ß` → `ss`),
other characters are dropped, and playlists are rewritten to match. The
tags inside each track are not changed, so titles still display as before.

Switching `-safe-names` on or off for an existing destination re-creates
every track whose name changes and deletes the old copy, so try `-dry-run`
first. Use the same setting on every run for a given destination.

```sh
./flacmirror -safe-names /Volumes/MusicHDD/FLAC /Volumes/SDCARD/Music
```

### Deletions and dry runs

Because the destination is kept as a full mirror, flac-mirror will delete
files on the destination that no longer have a matching source file. Before
doing so (unless `-y` is passed) it asks for confirmation:

```
This will permanently delete 12 file(s) from /Volumes/SDCARD/Music. Continue? [y/N]
```

For the same reason, flac-mirror refuses to run if the source is the same
folder as the destination or is inside it: your original files would be
among those deleted. It also refuses to delete anything if it finds no FLAC
tracks in the source, in case that's the wrong folder or an unmounted drive.

To see what a run would do without changing anything:

```sh
./flacmirror -dry-run /Volumes/MusicHDD/FLAC /Volumes/SDCARD/Music
```

### Free space

Before changing anything, flac-mirror works out how much space the sync needs
and compares it with what's free on the destination, counting the space freed
by deletions. If space is tight, MP3 sizes are estimated from each track's
length and `-bitrate`, which can take a minute for a large library on a slow
drive.

If the sync clearly won't fit, it stops without touching any files. If it's
close, it prints a warning and carries on. `-dry-run` shows the same figures.

## Project layout

```
cmd/flacmirror/       CLI entry point (flags, confirmation prompt, wiring)
internal/ffmpegutil/  ffmpeg detection + install instructions
internal/library/     scans the source tree and builds the sync plan
internal/profile/     loads and saves each destination's saved settings
internal/outputformat/ the supported output formats (extension, ffmpeg arguments)
internal/transcode/   runs ffmpeg to transcode tracks
internal/copyfile/    plain file copies + playlist rewriting
internal/diskspace/   free space lookup for each OS
internal/engine/      worker pool that executes a plan, emits progress events
internal/tui/         Bubble Tea progress UI
```

## Contributing

Bug reports and pull requests are welcome — see
[CONTRIBUTING.md](CONTRIBUTING.md) for how to build, test, and submit a
change. Found a security issue? See [SECURITY.md](SECURITY.md) instead of
opening a public issue.

## Acknowledgments

Built with the help of [Claude Code](https://claude.com/claude-code).

## License

[MIT](LICENSE)
