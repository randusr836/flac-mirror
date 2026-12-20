# flac-mirror

Keeps a playable copy of a FLAC music library on a destination such as an SD card or USB stick, for devices like car stereos and portable players.

## Language

**Source library**:
The folder tree of FLAC **Tracks**, **Playlists** and cover art that the user owns and edits. Never modified.
_Avoid_: input, music folder

**Destination**:
The folder (usually on removable media) that is kept as an exact mirror of its **Selection** of the **Source library** (all of it, when there is no **Selection**), in the chosen **Output format**.
_Avoid_: target, mirror (as a noun), SD card, device

**Profile**:
The saved settings of one **Destination**, kept on the **Destination** itself so they follow it wherever it is mounted: its **Selection**, **Output format** and naming choices.
_Avoid_: config, device configuration, preset

**Selection**:
The **Albums** and **Playlists** a **Profile** chooses from the **Source library** to put on its **Destination**: every **Track** of each chosen **Album**, plus each chosen **Playlist** and the **Tracks** it lists. It is a snapshot: **Albums** added to the **Source library** later are never included on their own.
_Avoid_: filter, rules, sync list

**Album**:
A folder that directly contains **Tracks** in the **Source library**, together with any disc subfolders (`CD1`, `Disc 2`). It is the smallest unit a **Selection** chooses directly. An Artist is only a grouping of **Albums** by their parent folder, never chosen as itself.
_Avoid_: release, record

**Missing Album**:
An **Album** in a **Selection** that no longer exists in the **Source library**, because it was renamed or deleted. It stays in the **Selection** until the user removes it.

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
