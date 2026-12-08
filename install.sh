#!/bin/sh
# Installe Octo : télécharge le binaire de la dernière version publiée dans
# ~/.local/bin (ou $OCTO_INSTALL_DIR). Ni sudo, ni Go, ni clé à fournir.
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

url="https://github.com/$repo/releases/latest/download/octo-$os-$arch"
tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
echo "Téléchargement de $url"
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$url" -o "$tmp"
else
  wget -qO "$tmp" "$url"
fi
mkdir -p "$dir"
chmod +x "$tmp"
mv "$tmp" "$dir/octo"
trap - EXIT
echo "Octo installé dans $dir/octo"

for tool in git tmux; do
  command -v "$tool" >/dev/null 2>&1 || echo "À installer aussi : $tool (voir le README)"
done
case ":$PATH:" in
  *":$dir:"*) echo "Lance : octo" ;;
  *) echo "Ajoute $dir à ton PATH, puis lance : octo" ;;
esac
