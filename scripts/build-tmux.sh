#!/bin/sh
# Compile un tmux autonome pour les postes sans droits d'administration :
# libevent et ncurses sont liées statiquement (tout statique sous Linux avec
# musl, seulement la bibliothèque système sous macOS). install.sh le
# télécharge quand tmux manque.
#
#   scripts/build-tmux.sh <fichier de sortie>
#
# Variables : CC, CFLAGS, HOST (compilation croisée, ex. x86_64-apple-darwin),
# STATIC=1 pour lier tout statiquement (Linux/musl).
set -eu

out="$1"
work="$(mktemp -d)"
prefix="$work/prefix"
mkdir -p "$prefix"
host=${HOST:+--host=$HOST}

fetch() { # url sha256
  name="$work/$(basename "$1")"
  curl -fsSL "$1" -o "$name"
  echo "$2  $name" | (sha256sum -c - 2>/dev/null || shasum -a 256 -c -) >/dev/null
  tar -xzf "$name" -C "$work"
}

fetch https://invisible-mirror.net/archives/ncurses/ncurses-6.5.tar.gz \
  136d91bc269a9a5785e5f9e980bc76ab57428f604ce3e5a5a90cebc767971cc6
fetch https://github.com/libevent/libevent/releases/download/release-2.1.12-stable/libevent-2.1.12-stable.tar.gz \
  92e6de1be9ec176428fd2367677e61ceffc2ee1cb119035037a27d346b0403bb
fetch https://github.com/tmux/tmux/releases/download/3.5a/tmux-3.5a.tar.gz \
  16216bd0877170dfcc64157085ba9013610b12b082548c7c9542cc0103198951

# Les descriptions de terminal sont lues sur le poste : on cherche partout
# où les distributions les rangent.
(cd "$work/ncurses-6.5" && ./configure $host --prefix="$prefix" --without-shared --with-normal \
  --without-debug --without-ada --without-cxx --without-cxx-binding --without-manpages --without-progs \
  --without-tests --enable-widec --disable-db-install \
  --with-default-terminfo-dir=/usr/share/terminfo \
  --with-terminfo-dirs="/etc/terminfo:/lib/terminfo:/usr/share/terminfo:/usr/lib/terminfo:/usr/share/lib/terminfo" \
  >/dev/null && make -j4 >/dev/null && make install >/dev/null)

(cd "$work/libevent-2.1.12-stable" && ./configure $host --prefix="$prefix" --disable-shared --enable-static \
  --disable-openssl --disable-samples --disable-libevent-regress >/dev/null && make -j4 >/dev/null && make install >/dev/null)

ldflags="-L$prefix/lib"
[ "${STATIC:-}" = 1 ] && ldflags="$ldflags -static"
# Toutes les façons dont configure cherche libevent et ncurses mènent à nos
# bibliothèques statiques : rien n'est pris sur le poste de compilation.
curses="-I$prefix/include/ncursesw"
(cd "$work/tmux-3.5a" && PKG_CONFIG_PATH="$prefix/lib/pkgconfig" \
  CPPFLAGS="-I$prefix/include $curses" LDFLAGS="$ldflags" \
  LIBTINFO_CFLAGS="$curses" LIBTINFO_LIBS="$prefix/lib/libncursesw.a" \
  LIBNCURSES_CFLAGS="$curses" LIBNCURSES_LIBS="$prefix/lib/libncursesw.a" \
  LIBEVENT_CORE_CFLAGS="-I$prefix/include" LIBEVENT_CORE_LIBS="$prefix/lib/libevent_core.a" \
  LIBEVENT_CFLAGS="-I$prefix/include" LIBEVENT_LIBS="$prefix/lib/libevent.a" \
  ./configure $host --disable-utf8proc >/dev/null && make -j4 >/dev/null)

cp "$work/tmux-3.5a/tmux" "$out"
strip "$out" 2>/dev/null || true
rm -rf "$work"
"$out" -V
