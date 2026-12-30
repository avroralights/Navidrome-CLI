#!/usr/bin/env bash
# Builds navicli and installs it for the current user (Linux).
set -euo pipefail
cd "$(dirname "$0")"

bin_dir="$HOME/.local/bin"

# Install anything missing with Homebrew.
for tool in go mpv; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        if ! command -v brew >/dev/null 2>&1; then
            echo "Please install '$tool' with your package manager, then run this again." >&2
            exit 1
        fi
        echo "Installing $tool..."
        brew install "$tool"
    fi
done

echo "Building navicli..."
mkdir -p "$bin_dir"
go build -o "$bin_dir/navicli" .
echo "Installed to $bin_dir/navicli"

case ":$PATH:" in
    *":$bin_dir:"*)
        echo "Type 'navicli' to start it."
        ;;
    *)
        echo "$bin_dir is not on your PATH. Add this line to ~/.bashrc (or your shell's"
        echo "config file), then open a new terminal:"
        echo '    export PATH="$HOME/.local/bin:$PATH"'
        ;;
esac
