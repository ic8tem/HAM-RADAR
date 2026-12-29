#!/usr/bin/env bash
# Crea i pacchetti di HAM-RADAR in dist/.
#   pacchetti/crea.sh              Windows 10/11, Linux (tar.gz, deb, rpm, Arch, Slackware) e BSD
#   pacchetti/crea.sh mac          app per macOS 13 e successivi
#   pacchetti/crea.sh windows7     Windows 7/8         \ con Go 1.20,
#   pacchetti/crea.sh mac-vecchi   macOS 10.13-12      / l'ultimo che li supporta
set -euo pipefail
cd "$(dirname "$0")/.."
VER=$(sed -n 's/^[[:space:]]*appVersion = "\(.*\)"/\1/p' main.go)
OUT=$PWD/dist; W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
mkdir -p "$OUT"
export CGO_ENABLED=0 GOTOOLCHAIN=local

go_build() { # so arch arm uscita [ldflags]
  echo "== $1/$2${3:+ v$3}"
  GOOS=$1 GOARCH=$2 GOARM=$3 go build -trimpath -ldflags "-s -w ${5:-}" -o "$4" .
}
windows() { # nome arch
  local d="$W/$1/HAM-RADAR"; mkdir -p "$d"
  go_build windows "$2" "" "$d/HAM-RADAR.exe" "-H windowsgui"
  sed 's/$/\r/' LEGGIMI.txt > "$d/LEGGIMI.txt"; cp LICENSE "$d/LICENSE.txt"
  (cd "$W/$1" && rm -f "$OUT/HAM-RADAR-$VER-$1.zip" && zip -qr "$OUT/HAM-RADAR-$VER-$1.zip" HAM-RADAR)
}
mac() { # nome arch versione-minima
  local a="$W/$1/HAM-RADAR.app/Contents"; mkdir -p "$a/MacOS" "$a/Resources"
  go_build darwin "$2" "" "$a/MacOS/ham-radar"
  sed "s/@VER@/$VER/; s/@MIN@/$3/" pacchetti/Info.plist > "$a/Info.plist"
  cp pacchetti/icona.icns "$a/Resources/"
  # firma locale ("ad hoc"): senza, sui Mac M1-M4 l'app risulta danneggiata
  if command -v codesign >/dev/null; then codesign --force -s - "$W/$1/HAM-RADAR.app"; else echo "   (non firmata: codesign c'è solo su Mac)"; fi
  cp LEGGIMI.txt LICENSE "$W/$1/"
  (cd "$W/$1" && rm -f "$OUT/HAM-RADAR-$VER-$1.zip" && zip -qry "$OUT/HAM-RADAR-$VER-$1.zip" HAM-RADAR.app LEGGIMI.txt LICENSE)
}
unix() { # nome so arch arm  -> tar.gz con installa.sh
  local d="$W/$1/ham-radar-$VER"; mkdir -p "$d"
  go_build "$2" "$3" "$4" "$d/ham-radar"
  cp pacchetti/installa.sh pacchetti/ham-radar.desktop LEGGIMI.txt LICENSE "$d/"; cp pacchetti/icona.png "$d/ham-radar.png"
  chmod 755 "$d/installa.sh"
  tar --owner=0 --group=0 -C "$W/$1" -czf "$OUT/ham-radar-$VER-$1.tar.gz" "ham-radar-$VER"
}
root() { # nome cartella : albero /usr dal pacchetto già compilato
  local s="$W/$1/ham-radar-$VER" r=$2
  install -Dm755 "$s/ham-radar" "$r/usr/bin/ham-radar"
  install -Dm644 "$s/ham-radar.desktop" "$r/usr/share/applications/ham-radar.desktop"
  install -Dm644 "$s/ham-radar.png" "$r/usr/share/icons/hicolor/256x256/apps/ham-radar.png"
  install -Dm644 LEGGIMI.txt "$r/usr/share/doc/ham-radar/LEGGIMI.txt"
  install -Dm644 LICENSE "$r/usr/share/licenses/ham-radar/LICENSE"
}
deb() { # nome arch-debian
  local r="$W/deb-$2"; root "$1" "$r"; mkdir -p "$r/DEBIAN"
  printf 'HAM-RADAR\nCopyright (C) 2026 Costantino Cerrotta IC8TEM\nLicense: GPL-3, /usr/share/common-licenses/GPL-3\n' > "$r/usr/share/doc/ham-radar/copyright"
  cat > "$r/DEBIAN/control" <<C
Package: ham-radar
Version: $VER
Architecture: $2
Maintainer: Costantino Cerrotta IC8TEM <ic8tem@gmail.com>
Installed-Size: $(du -sk "$r/usr" | cut -f1)
Section: hamradio
Priority: optional
Depends: ca-certificates, xdg-utils
Recommends: chromium | google-chrome-stable | chromium-browser | www-browser
Homepage: https://github.com/ic8tem/HAM-RADAR
Description: finds new amateur radio software on the web
 Searches GitHub, GitLab, Codeberg, Bing and DuckDuckGo for new or recently
 updated amateur radio software and marks what you have not seen yet.
C
  dpkg-deb --root-owner-group -Zxz -b "$r" "$OUT/ham-radar_${VER}_$2.deb" >/dev/null
}
rpm() { # nome arch-rpm
  command -v rpmbuild >/dev/null || { echo "   (rpmbuild assente: salto $2.rpm)"; return; }
  local r="$W/rpm-$2"; root "$1" "$r/tree"
  cat > "$r/ham-radar.spec" <<C
Name: ham-radar
Version: $VER
Release: 1
Summary: Finds new amateur radio software on the web
License: GPL-3.0-only
URL: https://github.com/ic8tem/HAM-RADAR
Requires: xdg-utils, ca-certificates
AutoReqProv: no
%define _build_id_links none
%define __os_install_post %{nil}
%define debug_package %{nil}
%description
Searches GitHub, GitLab, Codeberg, Bing and DuckDuckGo for new or recently
updated amateur radio software and marks what you have not seen yet.
%install
cp -a $r/tree/. %{buildroot}/
%files
/usr/bin/ham-radar
/usr/share/applications/ham-radar.desktop
/usr/share/icons/hicolor/256x256/apps/ham-radar.png
/usr/share/doc/ham-radar
/usr/share/licenses/ham-radar
C
  rpmbuild -bb --quiet --target "$2" --define "_topdir $r/top" --define "_rpmdir $OUT" \
    --define "_rpmfilename ham-radar-$VER-1.%%{ARCH}.rpm" "$r/ham-radar.spec"
}
arch() { # nome arch-pacman : pacchetto per Arch, Manjaro, EndeavourOS e per AUR
  local r="$W/arch-$2" t; root "$1" "$r"; t=$(git log -1 --format=%ct 2>/dev/null || date +%s)
  cat > "$r/.PKGINFO" <<C
pkgname = ham-radar
pkgbase = ham-radar
pkgver = $VER-1
pkgdesc = Finds new amateur radio software on the web
url = https://github.com/ic8tem/HAM-RADAR
builddate = $t
packager = Costantino Cerrotta IC8TEM <ic8tem@gmail.com>
size = $(du -sb "$r/usr" | cut -f1)
arch = $2
license = GPL-3.0-only
depend = ca-certificates
depend = xdg-utils
optdepend = chromium: finestra senza barre / window without browser bars
C
  find "$r" -exec touch -h -d "@$t" {} +
  (cd "$r"
   LANG=C bsdtar -czf .MTREE --format=mtree --uid 0 --gid 0 --uname root --gname root \
     --options='!all,use-set,type,uid,gid,mode,time,size,md5,sha256,link' .PKGINFO usr
   LANG=C bsdtar -cf - --uid 0 --gid 0 --uname root --gname root .PKGINFO .MTREE usr | zstd -q -19 -f -o "$OUT/ham-radar-$VER-1-$2.pkg.tar.zst")
}
slack() { # nome arch-slackware
  local r="$W/slk-$2"; root "$1" "$r"; mkdir -p "$r/install"
  { echo "ham-radar: ham-radar (finds new amateur radio software on the web)"; for _ in 1 2 3 4 5 6 7 8 9 10; do echo "ham-radar:"; done; } > "$r/install/slack-desc"
  tar --owner=0 --group=0 -C "$r" -cJf "$OUT/ham-radar-$VER-$2-1_ic8tem.txz" --transform 's|^\./\(.\)|\1|' ./
}

vecchio_go() { go version | grep -q 'go1\.20' || { echo "Per $1 serve Go 1.20" >&2; exit 1; }; }

case "${1:-}" in
windows7)
  vecchio_go "Windows 7"
  windows windows7-x64 amd64
  windows windows7-x86 386 ;;
mac-vecchi)
  vecchio_go "macOS 10.13"
  mac mac-legacy-intel amd64 10.13 ;;
mac)
  mac mac-apple-silicon arm64 13.0
  mac mac-intel amd64 13.0 ;;
"")
  windows windows-x64 amd64
  windows windows-x86 386
  windows windows-arm64 arm64
  unix linux-x64 linux amd64 ""
  unix linux-x86 linux 386 ""
  unix linux-arm64 linux arm64 ""
  unix linux-arm linux arm 6      # v6: va anche su Raspberry Pi 1 e Zero, e su armv7l
  unix linux-riscv64 linux riscv64 ""
  unix freebsd-amd64 freebsd amd64 ""
  unix freebsd-arm64 freebsd arm64 ""
  unix openbsd-amd64 openbsd amd64 ""
  unix netbsd-amd64 netbsd amd64 ""
  deb linux-x64 amd64;  deb linux-x86 i386;  deb linux-arm64 arm64;   deb linux-arm armhf
  rpm linux-x64 x86_64; rpm linux-x86 i686;  rpm linux-arm64 aarch64; rpm linux-arm armv7hl
  arch linux-x64 x86_64; arch linux-arm64 aarch64
  slack linux-x64 x86_64; slack linux-x86 i586; slack linux-arm64 aarch64; slack linux-arm arm
  ;;
*) echo "uso: $0 [mac|windows7|mac-vecchi]" >&2; exit 2 ;;
esac
ls -l "$OUT"
