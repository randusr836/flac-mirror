# Profile stored on the Destination

Each **Destination**'s **Profile** is a hidden file (`.flac-mirror.json`) at the root of the **Destination** itself, not in the user's config folder. A card or player is then recognised just by being given as the **Destination**: the **Profile** follows it to any computer and any mount point (`/Volumes/SDCARD`, `E:\`), with no profile names to pick and no fragile matching on volume UUIDs or labels, which differ by OS.

## Considered Options

- **User config folder** (`~/.config/flac-mirror`): survives a reformat of the card, but ties every **Profile** to one computer and needs a way to recognise which card is plugged in.
- **Both, with the config folder as a backup**: deferred until losing a **Profile** to a reformat is shown to matter.

## Consequences

- The full mirror must never delete the **Profile** as an orphan, nor count it in the space the mirror uses.
- Reformatting the **Destination** loses its **Profile**.
