# Bookmarks Watcher - justfile

binary_name := "bookmarks-watcher"
install_dir := env("HOME") / ".local/bin"
plist_name := "com.user.bookmarks-watcher.plist"
launch_agents := env("HOME") / "Library/LaunchAgents"

# Default recipe - show help
default:
    @just --list

# Build the Go binary
build:
    go build -o {{binary_name}} .

# Install binary to ~/.local/bin
install: build
    mkdir -p {{install_dir}}
    # ponytail: install(1) not cp -- cp rewrites the same inode, and overwriting a
    # running Mach-O that way makes macOS SIGKILL it on the next exec.
    install -m 755 {{binary_name}} {{install_dir}}/{{binary_name}}
    @echo "Installed {{binary_name}} to {{install_dir}}"

# Generate and install the plist with correct paths
install-plist: install
    #!/usr/bin/env bash
    set -euo pipefail

    mkdir -p "{{launch_agents}}"

    # Read current environment variables from existing plist or use defaults
    BOOKMARKS_SOURCE="${BOOKMARKS_SOURCE:-$HOME/Downloads/bookmarks}"
    BOOKMARKS_DEST="${BOOKMARKS_DEST:-}"

    # Try to read existing values from current plist if it exists
    if [[ -f "{{plist_name}}" ]]; then
        existing_source=$(plutil -extract EnvironmentVariables.BOOKMARKS_SOURCE raw "{{plist_name}}" 2>/dev/null || echo "")
        existing_dest=$(plutil -extract EnvironmentVariables.BOOKMARKS_DEST raw "{{plist_name}}" 2>/dev/null || echo "")
        [[ -n "$existing_source" ]] && BOOKMARKS_SOURCE="$existing_source"
        [[ -n "$existing_dest" ]] && BOOKMARKS_DEST="$existing_dest"
    fi

    if [[ -z "$BOOKMARKS_DEST" ]]; then
        echo "Error: BOOKMARKS_DEST not set. Either:"
        echo "  1. Set it in the existing {{plist_name}} file"
        echo "  2. Export BOOKMARKS_DEST before running: export BOOKMARKS_DEST=/path/to/vault/bookmarks"
        exit 1
    fi

    cat > "{{launch_agents}}/{{plist_name}}" << EOF
    <?xml version="1.0" encoding="UTF-8"?>
    <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
    <plist version="1.0">
    <dict>
        <key>Label</key>
        <string>com.user.bookmarks-watcher</string>

        <key>ProgramArguments</key>
        <array>
            <string>{{install_dir}}/{{binary_name}}</string>
        </array>

        <key>EnvironmentVariables</key>
        <dict>
            <key>BOOKMARKS_SOURCE</key>
            <string>${BOOKMARKS_SOURCE}</string>
            <key>BOOKMARKS_DEST</key>
            <string>${BOOKMARKS_DEST}</string>
            <key>PATH</key>
            <string>${HOME}/.cargo/bin:${HOME}/.local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
        </dict>

        <key>RunAtLoad</key>
        <true/>

        <key>KeepAlive</key>
        <true/>

        <key>StandardOutPath</key>
        <string>/tmp/bookmarks-watcher.log</string>

        <key>StandardErrorPath</key>
        <string>/tmp/bookmarks-watcher.log</string>
    </dict>
    </plist>
    EOF

    echo "Installed plist to {{launch_agents}}/{{plist_name}}"
    echo "  Binary: {{install_dir}}/{{binary_name}}"
    echo "  Source: ${BOOKMARKS_SOURCE}"
    echo "  Dest:   ${BOOKMARKS_DEST}"

# Load the launchd service
load: unload
    launchctl load {{launch_agents}}/{{plist_name}}
    @echo "Service loaded"

# Unload the launchd service
unload:
    -launchctl unload {{launch_agents}}/{{plist_name}}
    @echo "Service unloaded"

# Restart the service
restart: unload load
    @echo "Service restarted"

# Full install: build, install binary, install plist, and load service
setup: install-plist load
    @echo "Setup complete! Service is running."

# Uninstall everything
uninstall: unload
    rm -f {{install_dir}}/{{binary_name}}
    rm -f {{launch_agents}}/{{plist_name}}
    @echo "Uninstalled {{binary_name}} and removed plist"

# Show service status
status:
    @launchctl list | grep bookmarks-watcher || echo "Service not loaded"

# Tail the log file
logs:
    tail -f /tmp/bookmarks-watcher.log

# Show last 50 lines of logs
logs-last:
    tail -50 /tmp/bookmarks-watcher.log

# Clean build artifacts
clean:
    rm -f {{binary_name}}
