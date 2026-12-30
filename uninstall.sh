#!/usr/bin/env bash
# Removes navicli, and optionally your saved data (Linux).
set -euo pipefail

program="$HOME/.local/bin/navicli"
data_dir="$HOME/Navidrome-CLI"

if [ -e "$program" ]; then
    rm -f -- "$program"
    echo "Removed $program"
else
    echo "navicli is not installed in $HOME/.local/bin"
fi

if [ -d "$data_dir" ]; then
    answer=""
    read -r -p "Also delete your saved profiles, settings and queue? [y/N] " answer || true
    case "$answer" in
        [yY] | [yY][eE][sS])
            # Only the app's own files: the source code may be cloned here too.
            rm -f -- "$data_dir/profiles.json" "$data_dir/settings.json" \
                "$data_dir/queue.json" "$data_dir/queue.json.tmp"
            rmdir -- "$data_dir" 2>/dev/null || true
            echo "Deleted your saved data."
            ;;
        *)
            echo "Kept your data in $data_dir"
            ;;
    esac
fi

echo "Go and mpv were left installed."
