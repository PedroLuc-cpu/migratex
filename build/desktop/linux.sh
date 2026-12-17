#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
raiz=$PWD
mkdir -p bin
npm --prefix web ci
cd cmd/migratex-desktop
wails build -m -tags webkit2_41
pacote=$(mktemp -d)
trap 'rm -rf -- "$pacote"' EXIT
install -Dm755 build/bin/MigrateX "$pacote/usr/bin/migratex-desktop"
install -Dm644 build/appicon.png "$pacote/usr/share/icons/hicolor/512x512/apps/migratex.png"
mkdir -p "$pacote/DEBIAN" "$pacote/usr/share/applications"
cat > "$pacote/DEBIAN/control" <<EOF
Package: migratex-desktop
Version: 0.1.0
Architecture: $(dpkg --print-architecture)
Maintainer: MigrateX
Depends: libgtk-3-0, libwebkit2gtk-4.1-0, libsecret-tools, xdg-utils
Description: Console de engenharia de dados para PostgreSQL
EOF
cat > "$pacote/usr/share/applications/migratex.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=MigrateX Desktop
Exec=/usr/bin/migratex-desktop
Icon=migratex
Terminal=false
Categories=Development;Database;
EOF
dpkg-deb --root-owner-group --build "$pacote" "$raiz/bin/migratex-desktop.deb"
