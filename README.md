# mainframe

A terminal journal. Each entry asks you to rate your happiness and energy from
1 to 5, then asks for your mood, what happened, and what's on your mind. It
stamps the current date and saves the entry as a markdown file in a folder you
choose.

## Usage

```
mainframe new            write a new entry (default)
mainframe list           list entries, newest first
mainframe folder [path]  show or change the journal folder
```

On first run mainframe asks where to keep entries and remembers the answer in
your config folder (`mainframe/config.json` under your OS config directory).
Set `MAINFRAME_CONFIG` to use a different config file.

## Entry format

Entries are named `YYYY-MM-DD.md`. If today already has an entry, `mainframe
new` asks whether to edit it or start a new one; a second entry on the same day
gets the time added, such as `2026-11-28-2145.md`. When editing, press Enter to
keep an answer as it is.

```markdown
---
date: 2026-11-28T13:30:00-06:00
happiness: 4
energy: 3
---

# Saturday, November 28, 2026

Happiness: 4/5 · Energy: 3/5

## Mood

## What happened

## What's on my mind
```

## Building

Requires Go 1.24 or newer.

```
go build -o mainframe ./cmd/mainframe
go test ./...
```
