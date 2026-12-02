#!/bin/sh
set -eu

ROOT="https://github.com/srshkn/cogbench"
: "${HOME:?HOME must be set}"

for tool in curl tar awk mktemp install; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "Required command not found: $tool" >&2
    exit 1
  }
done
if ! command -v sha256sum >/dev/null 2>&1 &&
   ! command -v shasum >/dev/null 2>&1; then
  echo "Required command not found: sha256sum or shasum" >&2
  exit 1
fi

case "$(uname -s)" in
  Linux)  os=linux ;;
  Darwin) os=darwin ;;
  *) echo "Unsupported OS" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported CPU architecture" >&2; exit 1 ;;
esac

latest_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' \
  "$ROOT/releases/latest")
tag=${latest_url##*/}
if ! printf '%s\n' "$tag" | grep -Eq '^v[0-9][0-9A-Za-z.+_-]*$'; then
  echo "Cannot determine latest version: $tag" >&2
  exit 1
fi
version=${tag#v}
asset="cog_${version}_${os}_${arch}.tar.gz"
base="$ROOT/releases/download/$tag"

tmp=$(mktemp -d)
staged=
cleanup() {
  rm -rf "$tmp"
  if [ -n "$staged" ]; then rm -f "$staged"; fi
}
trap cleanup 0
trap 'exit 1' HUP INT TERM

curl -fsSL "$base/$asset" -o "$tmp/$asset"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"
expected=$(awk -v file="$asset" \
  '{name=$2; sub(/^\*/, "", name); if (name == file) {print tolower($1); exit}}' \
  "$tmp/checksums.txt")
if [ "${#expected}" -ne 64 ] ||
   printf '%s' "$expected" | grep -q '[^0-9a-f]'; then
  echo "Valid SHA-256 checksum not found for $asset" >&2
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp/$asset")
else
  actual=$(shasum -a 256 "$tmp/$asset")
fi
actual=${actual%% *}
if [ "$actual" != "$expected" ]; then
  echo "SHA-256 mismatch" >&2
  exit 1
fi

# Extract only the expected executable; reject links and non-regular files.
tar -xzf "$tmp/$asset" -C "$tmp" cog
if [ ! -f "$tmp/cog" ] || [ -L "$tmp/cog" ]; then
  echo "Archive must contain a regular file named cog" >&2
  exit 1
fi
bin_dir="$HOME/.local/bin"
mkdir -p "$bin_dir"
# Stage on the destination filesystem, then atomically replace the executable.
staged=$(mktemp "$bin_dir/.cog-install.XXXXXXXX")
install -m 755 "$tmp/cog" "$staged"
if [ -d "$bin_dir/cog" ]; then
  echo "Install destination is a directory: $bin_dir/cog" >&2
  exit 1
fi
mv -f "$staged" "$bin_dir/cog"
staged=

# Keep the shared bin directory on PATH after uninstall: other tools may use it.
path_line='case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac'
add_path() {
  if ! grep -Fqx "$path_line" "$1" 2>/dev/null &&
     ! grep -Fqx 'export PATH="$HOME/.local/bin:$PATH"' "$1" 2>/dev/null; then
    printf '\n# CogBench: shared user executables\n%s\n' "$path_line" >> "$1"
  fi
}
case "${SHELL:-}" in
  */zsh)
    mkdir -p "${ZDOTDIR:-$HOME}"
    add_path "${ZDOTDIR:-$HOME}/.zshrc"
    ;;
  */bash)
    add_path "$HOME/.bashrc"
    # Bash login shells read only the first existing file in this order.
    if [ -f "$HOME/.bash_profile" ]; then
      add_path "$HOME/.bash_profile"
    elif [ -f "$HOME/.bash_login" ]; then
      add_path "$HOME/.bash_login"
    else
      add_path "$HOME/.profile"
    fi
    ;;
  */fish)
    config_dir=${XDG_CONFIG_HOME:-$HOME/.config}
    case "$config_dir" in /*) ;; *) config_dir="$HOME/.config" ;; esac
    mkdir -p "$config_dir/fish/conf.d"
    fish_line='if not contains -- "$HOME/.local/bin" $PATH; set -gx PATH "$HOME/.local/bin" $PATH; end'
    if ! grep -Fqx "$fish_line" "$config_dir/fish/conf.d/cogbench.fish" 2>/dev/null; then
      printf '\n# CogBench: shared user executables\n%s\n' "$fish_line" >> "$config_dir/fish/conf.d/cogbench.fish"
    fi
    ;;
  */sh|*/dash|*/ksh) add_path "$HOME/.profile" ;;
  *) echo "Add $bin_dir to your shell's PATH to run cog." ;;
esac

echo "CogBench $version installed successfully."
echo "Open a new terminal and run: cog --help"
