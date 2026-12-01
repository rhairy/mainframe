# mainframe

A terminal journal. Each journal entry asks you to rate your happiness and energy from
1 to 5, then asks for your mood, what happened, what's on your mind, what
your future self would thank you for doing today, and what you're grateful
for. It stamps the current date and saves the entry as a markdown file in a
folder you choose. It also has an album review template for logging the
records you listen to.

## Usage

```
mainframe                browse, read and edit entries
mainframe new            write a new entry (asks: journal entry or album review)
mainframe new journal    write a journal entry, skipping the question
mainframe new album      write an album review (also `mainframe album`)
mainframe list           print entries, newest first
mainframe search QUERY   print entries matching QUERY (--files for paths only)
mainframe folder [path]  show or change the journal folder
mainframe tidy           move entries into year/month folders and add
                         summary: "n/a" to entries without one
```

### Keys

| Screen | Keys |
| --- | --- |
| Browse | `↑/↓` move · `enter` read · `e` edit · `o` open in your editor · `n` new · `t` show all / journal / albums · `/` search · `s` settings · `q` quit |
| Read | `↑/↓` scroll · `e` edit · `o` open in your editor · `esc` back |
| New entry | `j` journal entry · `a` album review · `↑/↓` + `enter` choose · `esc` back |
| Write/edit | `1`-`5` or `←/→` rate · `y`/`n` answer listen again · `tab` next field · `ctrl+s` save · `esc` cancel |

`o` uses the `editor` setting in the config file, then `$VISUAL`, then
`$EDITOR`, then nano or vim (Notepad on Windows).

On first run mainframe asks where to keep entries, suggesting
`~/Documents/mainframe-journal` (a folder iCloud, OneDrive or Google Drive often back
up), and remembers the answer in
your config folder (`mainframe/config.json` under your OS config directory).
Set `MAINFRAME_CONFIG` to use a different config file.

Each entry also has a one-line **summary** and **tags**, typed on the write
screen just under the ratings (tags are comma separated). The summary is what
the index shows for the entry; entries without one show "n/a".

Entries written before mainframe are read too: free text above the first
`##` section appears as Notes, `mood:` ratings count as happiness, and
headings like "On my mind" or "Grateful for" match mainframe's prompts.
Saving one of these keeps its layout, keys, comments and extra sections.

## Album reviews

Press `n` on the main screen and choose **Album review** (or press `a`), or
run `mainframe new album`, to review an album.
The form asks for the album, artist, a 1 to 5 rating, the standout track,
whether you'd listen again (yes/no), a one-line summary and tags, then has a
Thoughts box for anything longer. On the index a review shows as `LP 4` in
the rating column, with the album's name before its summary. Press `t` to
switch the index between all entries, journal entries only and album reviews
only; `esc` goes back to all.

Reviews are saved next to journal entries in the year/month folders, named
after the album, such as `2026/11/2026-11-30-album-night-shift.md`. They
don't count as "today's entry" when you start a journal entry.

```markdown
---
type: album
date: 2026-11-30T20:15:00-06:00
album: "Night Shift"
artist: "The Furnace Hands"
rating: 4
standout: "Coolant"
listen_again: yes
summary: "Heavy, warm and better on side two"
tags: [rock, live]
---

# Night Shift by The Furnace Hands

Rating: 4/5 · Listen again: yes

## Thoughts
```

## Searching

Press `/` on the main screen and type; the list filters as you go. `enter`
keeps the filter, `esc` clears it. The same queries work on the command line
with `mainframe search`. Terms are combined, so every one must match:

| Query | Finds entries |
| --- | --- |
| `heater` | containing the word anywhere |
| `"long shift"` | containing the exact phrase |
| `mood:tired` | with the word in the Mood section |
| `tag:guitar`, `#guitar` | with that tag |
| `h:>=4`, `happiness:2` | by happiness rating (`=`, `<`, `<=`, `>`, `>=`) |
| `e:<3`, `energy:5` | by energy rating |
| `type:album`, `type:journal` | album reviews or journal entries only |
| `r:>=4`, `rating:5` | by album review rating |
| `since:2026-11-01`, `until:2026-11-30`, `on:2026-11-28` | by date |
| `since:7d`, `since:2w`, `since:3m`, `since:1y`, `since:yesterday` | by relative date |

For example, `mainframe search work e:<=2 since:1m` lists low-energy entries
mentioning work from the last month. Entries are still plain markdown, so
tools like `grep` and `rg` work on the folder too.

## Look and feel

mainframe draws an old phosphor-terminal screen: a dark background, green
text (amber is available), a framed display with a clock, and a short boot
log on start-up. Press `s` on the main screen to change:

- **Phosphor colour:** green or amber
- **Style:** CRT (clean phosphor screen) or LO-FI (ASCII borders, dithered
  blocks, washed-out colours and a block-letter logo)
- **Boot sequence:** on by default; any key skips it
- **Scanlines:** darker alternate rows
- **Typewriter text:** entries type themselves out when opened; any key shows all
- **Signal noise:** faint static drifting in empty space, with the odd glitch
  (never shown while writing)

These settings are saved in the config file. Colours look best in a terminal
with true-colour support, such as iTerm2, Ghostty or Windows Terminal; other
terminals get the closest available colours.

For real CRT glow, curvature and scanlines, run mainframe inside a terminal
that emulates them, such as [cool-retro-term](https://github.com/Swordfish90/cool-retro-term)
(macOS and Linux) or Windows Terminal with its retro terminal effect enabled.

## Entry format

Entries are named `YYYY-MM-DD.md`. If today already has an entry, starting a
new one asks whether to edit it instead; a second entry on the same day
gets the time added, such as `2026-11-28-2145.md`. When editing, press Enter to
keep an answer as it is.

```markdown
---
date: 2026-11-28T13:30:00-06:00
happiness: 4
energy: 3
summary: "One sentence about the day"
tags: [work, running]
---

# Saturday, November 28, 2026

Happiness: 4/5 · Energy: 3/5

## Mood

## What happened

## What's on my mind

## What would my future self thank me for doing today?

## What am I grateful for today?
```

## Building

Requires Go 1.24 or newer.

```
go build -o mainframe ./cmd/mainframe
go test ./...
```
