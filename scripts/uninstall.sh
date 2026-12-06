#!/bin/sh
set -eu
: "${HOME:?HOME must be set}"

purge=false
case "$#" in
  0) ;;
  1) case "$1" in
       --purge) purge=true ;;
       --help|-h) echo "Usage: $0 [--purge]"; exit 0 ;;
       *) echo "Usage: $0 [--purge]" >&2; exit 1 ;;
     esac ;;
  *) echo "Usage: $0 [--purge]" >&2; exit 1 ;;
esac
os=$(uname -s)
case "$os" in
  Darwin|Linux) ;;
  *) echo "Unsupported OS" >&2; exit 1 ;;
esac

rm -f "$HOME/.local/bin/cog"
# Retain the shared ~/.local/bin PATH entry for other installed tools.
if [ "$purge" = true ]; then
  if [ "$os" = Darwin ]; then
    rm -rf "$HOME/Library/Application Support/CogBench"
    rm -rf "$HOME/Library/Caches/CogBench"
    rm -rf "$HOME/Library/Logs/CogBench"
  else
    # Match the application's defaultPath: ignore relative XDG paths.
    config_dir=${XDG_CONFIG_HOME:-$HOME/.config}
    data_dir=${XDG_DATA_HOME:-$HOME/.local/share}
    cache_dir=${XDG_CACHE_HOME:-$HOME/.cache}
    state_dir=${XDG_STATE_HOME:-$HOME/.local/state}
    case "$config_dir" in /*) ;; *) config_dir="$HOME/.config" ;; esac
    case "$data_dir" in /*) ;; *) data_dir="$HOME/.local/share" ;; esac
    case "$cache_dir" in /*) ;; *) cache_dir="$HOME/.cache" ;; esac
    case "$state_dir" in /*) ;; *) state_dir="$HOME/.local/state" ;; esac
    rm -rf "$config_dir/cogbench" "$data_dir/cogbench" "$cache_dir/cogbench" "$state_dir/cogbench"
  fi
  echo "CogBench application data removed"
fi
echo "CogBench executable removed"
