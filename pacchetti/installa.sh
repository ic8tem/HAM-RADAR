#!/bin/sh
# Installa HAM-RADAR per l'utente (o per tutti, se lanciato da root). Disinstallare: ./installa.sh --rimuovi
set -e
cd "$(dirname "$0")"
if [ "$(id -u)" = 0 ]; then P=/usr/local; else P="$HOME/.local"; fi
B="$P/bin/ham-radar"; D="$P/share/applications/ham-radar.desktop"; I="$P/share/icons/hicolor/256x256/apps/ham-radar.png"
if [ "$1" = "--rimuovi" ]; then rm -f "$B" "$D" "$I"; echo "HAM-RADAR rimosso (i dati in ~/.config/HAM-RADAR restano)."; exit 0; fi
mkdir -p "$P/bin" "$(dirname "$D")" "$(dirname "$I")"
cp ham-radar "$B"; chmod 755 "$B"
sed "s|^Exec=.*|Exec=\"$B\"|" ham-radar.desktop > "$D"
cp ham-radar.png "$I"
echo "Installato: $B"
