# Download to Vault

Watches for certain downloaded files and moves them to your Obsidian vault.

Currently just watches for new markdown bookmarks from [MarkDownload](https://github.com/deathau/markdownload/tree/main) and moves them to your vault.

Written with Claude Code.

## Installation

Requires [just](https://github.com/casey/just). (easy command if you have cargo: `cargo install just`)

Also requires `jdex` on `PATH` — each moved bookmark is handed to `jdex suggest --auto` for Johnny Decimal placement.

1. Set your destination path:
   ```bash
   export BOOKMARKS_DEST=~/path/to/vault/bookmarks
   ```

2. Install and start:
   ```bash
   just setup
   ```

This builds the binary, installs it to `~/.local/bin`, creates the launchd plist, and starts the service.

## Configuration

### Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `BOOKMARKS_DEST` | Yes | - | Destination folder for bookmarks |
| `BOOKMARKS_SOURCE` | No | `~/Downloads/bookmarks` | Source folder to watch |

## Management

```bash
just status    # Check if service is running
just restart   # Restart the service
just unload    # Stop the service
just load      # Start the service
just logs      # Tail the log file
just uninstall # Remove binary and plist
```

## Manual Usage

```bash
export BOOKMARKS_DEST=~/vault/bookmarks
just build
./bookmarks-watcher
```

## Notifications

| Notification | Meaning | Action Taken |
|--------------|---------|--------------|
| **Bookmark saved: {file}** | Valid markdown with frontmatter | File moved to destination |
| **Missing frontmatter: {file}** | Markdown file lacks YAML frontmatter | File still moved (warning only) |
| **Invalid file type: {file}** | Non-markdown file detected | File skipped, left in source |

## Behavior

- Polls source folder every 500ms
- Creates source folder if missing
- Moves folders as-is (MarkDownload page assets)
- Overwrites existing files at destination
- Runs `jdex suggest --auto --dir <moved path>` after each successful move
- Tracks processed files by name + modification time
- Graceful shutdown on SIGINT/SIGTERM
