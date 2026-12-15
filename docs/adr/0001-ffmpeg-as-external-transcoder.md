# ffmpeg as the external transcoder

flac-mirror **Transcodes** by running the user's installed `ffmpeg`, rather than using an encoder built into the binary. Pure-Go MP3 encoders give noticeably worse quality at the same bitrate than LAME. Linking LAME (or another C encoder) through cgo would break the simple `CGO_ENABLED=0` cross-compiled release builds for macOS, Linux and Windows. ffmpeg also gives us tag and cover-art handling, and any future **Output format**, mostly as a different set of arguments.

## Consequences

- Package-manager distributions (Homebrew, Linux packages) declare ffmpeg as a dependency so it is always installed.
- The program itself checks for ffmpeg only when the chosen **Output format** needs **Transcoding**. With `-output-format flac`, users of the plain release binary or `go install` never need it.
