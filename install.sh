#!/bin/sh
# Installe Octo dans ~/.local/bin (ou $OCTO_INSTALL_DIR), avec tmux s'il
# manque ou s'il est trop ancien. Ni sudo, ni Go, ni clé à fournir.
#
#   curl -fsSL https://raw.githubusercontent.com/skyreks00/octo/main/install.sh | sh
set -eu

repo="skyreks00/octo"
dir="${OCTO_INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "Octo fonctionne sous Linux et macOS (sous Windows : WSL)." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "Processeur non pris en charge : $(uname -m)" >&2; exit 1 ;;
esac

base="https://github.com/$repo/releases/latest/download"
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

# get télécharge un binaire de la dernière version dans $dir.
get() {
  echo "Téléchargement de $1"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$base/$1-$os-$arch" -o "$tmp"
  else
    wget -qO "$tmp" "$base/$1-$os-$arch"
  fi
  mkdir -p "$dir"
  chmod +x "$tmp"
  mv "$tmp" "$dir/$1"
}

get octo
echo "Octo installé dans $dir/octo"

# tmux 3.0 au moins ; sinon, celui d'Octo, à côté de lui.
tmux_ok() {
  v="$("$1" -V 2>/dev/null | sed -n 's/^tmux [^0-9]*\([0-9][0-9]*\).*/\1/p')"
  [ -n "$v" ] && [ "$v" -ge 3 ]
}
if command -v tmux >/dev/null 2>&1 && tmux_ok tmux; then
  :
elif [ -x "$dir/tmux" ] && tmux_ok "$dir/tmux"; then
  :
else
  get tmux
  echo "tmux installé dans $dir/tmux (sans sudo)"
fi
trap - EXIT

command -v git >/dev/null 2>&1 || echo "Il faut aussi git (voir le README)."
case ":$PATH:" in
  *":$dir:"*) echo "Lance : octo" ;;
  *) echo "Ajoute $dir à ton PATH, puis lance : octo" ;;
esac
