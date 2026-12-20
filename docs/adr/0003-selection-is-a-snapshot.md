# Selection is a snapshot of Albums

A **Selection** stores the exact **Albums** chosen, not rules. Ticking an Artist only ticks the **Albums** it has at that moment, and **Albums** added to the **Source library** later never reach a **Destination** until someone chooses them. The aim is "deep listening": a **Destination** holds music that was deliberately picked, Album by Album, rather than growing on its own. Do not "fix" this by making Artist selections include future **Albums**.

## Considered Options

- **Rule-like selections** (an Artist means "this Artist, including future Albums"): less upkeep, but it fills the **Destination** with music nobody chose, which is the opposite of the intent.

## Consequences

- A renamed or deleted **Album** can't be told apart, so it becomes a **Missing Album**: the run warns about it, and it stays in the **Selection** until the user removes it, rather than vanishing from their player silently.
- Individual **Tracks** can't be chosen directly. They can reach a **Destination** only through a chosen **Playlist**.
