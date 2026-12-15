# flac-mirror

Keeps a playable copy of a FLAC music library on a destination such as an SD card or USB stick, for devices like car stereos and portable players.

## Language

**Source library**:
The folder tree of FLAC **Tracks**, **Playlists** and cover art that the user owns and edits. Never modified.
_Avoid_: input, music folder

**Destination**:
The folder (usually on removable media) that is kept as an exact mirror of the **Source library**, in the chosen **Output format**.
_Avoid_: target, mirror (as a noun), SD card

**Track**:
One song: a `.flac` file in the **Source library**, and the file it becomes on the **Destination**.
_Avoid_: song file, audio file

**Playlist**:
An `.m3u`/`.m3u8` file listing **Tracks**, rewritten so its entries point at the **Tracks**' names on the **Destination**.

**Output format**:
The kind of audio file every **Track** becomes on the **Destination**, such as `mp3` (the default) or `flac`. When it is `flac`, **Tracks** are copied unchanged instead of being **Transcoded**.
_Avoid_: codec, target format, mode, format (on its own: ambiguous with the source's format)

**Transcode**:
To re-encode a FLAC **Track** into a different **Output format**.
_Avoid_: convert, encode
