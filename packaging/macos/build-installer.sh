#!/bin/bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
VERSION="${VERSION:-2.1.2}"
PKG_ID="com.asif.devfocus-os.pkg"

BUILD_DIR="$ROOT_DIR/build/pkg"
DIST_DIR="$ROOT_DIR/dist"
PAYLOAD_DIR="$BUILD_DIR/payload"
SCRIPTS_DIR="$BUILD_DIR/scripts"
DMG_STAGE="$BUILD_DIR/dmg"
APP_BUNDLE="$PAYLOAD_DIR/Applications/DevFocus OS.app"

rm -rf "$BUILD_DIR" "$DIST_DIR"
mkdir -p "$PAYLOAD_DIR/usr/local/bin" "$APP_BUNDLE/Contents/MacOS" "$APP_BUNDLE/Contents/Resources" "$SCRIPTS_DIR" "$DIST_DIR" "$DMG_STAGE"

echo "==> 1/6 Building Universal Go daemon binary (arm64 + amd64)..."
cd "$ROOT_DIR"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$BUILD_DIR/devfocus-os-arm64" ./cmd/devfocus-os
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$BUILD_DIR/devfocus-os-amd64" ./cmd/devfocus-os
lipo -create -output "$PAYLOAD_DIR/usr/local/bin/devfocus-os" \
  "$BUILD_DIR/devfocus-os-arm64" \
  "$BUILD_DIR/devfocus-os-amd64"
chmod 755 "$PAYLOAD_DIR/usr/local/bin/devfocus-os"
# Ad-hoc sign with explicit bundle-style identifier so macOS Login Items shows com.asif.devfocus-os instead of a.out
codesign --force --sign - --identifier com.asif.devfocus-os "$PAYLOAD_DIR/usr/local/bin/devfocus-os" >/dev/null 2>&1 || true

echo "==> 2/6 Building native macOS Menu Bar GUI app (DevFocus OS.app)..."
swiftc -swift-version 5 -O -target arm64-apple-macosx13.0 \
  -framework Cocoa -framework WebKit \
  "$ROOT_DIR/macos-app/main.swift" \
  -o "$BUILD_DIR/DevFocusOSMenuBar-arm64"

if swiftc -swift-version 5 -O -target x86_64-apple-macosx13.0 \
  -framework Cocoa -framework WebKit \
  "$ROOT_DIR/macos-app/main.swift" \
  -o "$BUILD_DIR/DevFocusOSMenuBar-x86_64" >/dev/null 2>&1; then
  lipo -create -output "$APP_BUNDLE/Contents/MacOS/DevFocusOSMenuBar" \
    "$BUILD_DIR/DevFocusOSMenuBar-arm64" \
    "$BUILD_DIR/DevFocusOSMenuBar-x86_64"
else
  cp "$BUILD_DIR/DevFocusOSMenuBar-arm64" "$APP_BUNDLE/Contents/MacOS/DevFocusOSMenuBar"
fi
chmod 755 "$APP_BUNDLE/Contents/MacOS/DevFocusOSMenuBar"
cp "$ROOT_DIR/macos-app/Info.plist" "$APP_BUNDLE/Contents/Info.plist"
if [ -f "$ROOT_DIR/macos-app/AppIcon.icns" ]; then
  cp "$ROOT_DIR/macos-app/AppIcon.icns" "$APP_BUNDLE/Contents/Resources/AppIcon.icns"
fi

# Ad-hoc sign the app bundle so macOS accepts it cleanly on Apple Silicon
codesign --force --deep --sign - "$APP_BUNDLE" >/dev/null 2>&1 || true

echo "==> 3/6 Preparing installer scripts..."
cp "$ROOT_DIR/packaging/macos/scripts/postinstall" "$SCRIPTS_DIR/postinstall"
chmod 755 "$SCRIPTS_DIR/postinstall"

echo "==> 4/6 Building component package (non-relocatable)..."
pkgbuild --analyze --root "$PAYLOAD_DIR" "$BUILD_DIR/components.plist"
/usr/libexec/PlistBuddy -c "Set :0:BundleIsRelocatable false" "$BUILD_DIR/components.plist" >/dev/null 2>&1 || true
pkgbuild \
  --root "$PAYLOAD_DIR" \
  --component-plist "$BUILD_DIR/components.plist" \
  --scripts "$SCRIPTS_DIR" \
  --identifier "$PKG_ID" \
  --version "$VERSION" \
  --install-location "/" \
  "$BUILD_DIR/DevFocus-OS-component.pkg"

echo "==> 5/6 Building macOS Product Installer (.pkg)..."
PKG_OUT="$DIST_DIR/DevFocus-OS-${VERSION}.pkg"
productbuild \
  --distribution "$ROOT_DIR/packaging/macos/distribution.xml" \
  --resources "$ROOT_DIR/packaging/macos/resources" \
  --package-path "$BUILD_DIR" \
  "$PKG_OUT"

echo "==> 6/6 Building macOS Disk Image (.dmg)..."
cp "$PKG_OUT" "$DMG_STAGE/Install DevFocus OS.pkg"

cat > "$DMG_STAGE/Open DevFocus Settings.command" <<'EOF'
#!/bin/bash
open "http://127.0.0.1:8788"
EOF
chmod 755 "$DMG_STAGE/Open DevFocus Settings.command"

cat > "$DMG_STAGE/Uninstall DevFocus OS.command" <<'EOF'
#!/bin/bash
echo "=== DevFocus OS Uninstaller ==="
echo "You will be asked for your Mac Admin password (sudo) and your DevFocus OS Master Password."
echo ""
sudo /usr/local/bin/devfocus-os uninstall
echo ""
read -n 1 -s -r -p "Press any key to close..."
EOF
chmod 755 "$DMG_STAGE/Uninstall DevFocus OS.command"

cat > "$DMG_STAGE/ReadMe.txt" <<'EOF'
DevFocus OS — System-Wide YouTube Focus Daemon & Menu Bar App for macOS
=======================================================================

1. Double-click "Install DevFocus OS.pkg" to install.
   (If macOS Gatekeeper warns about an unsigned local package, Right-Click -> Open -> Open.)
2. Follow the prompt to create your Master Password (min 8 characters).
3. Look in your top macOS Menu Bar (next to the Battery & Wi-Fi icons) — DevFocus OS
   shows your live remaining time for non-dev YouTube topics!
4. Click the Menu Bar timer anytime to:
   - Start / Stop your 2-hour daily Free / Other Mode
   - Unlock extra time using your Master Password
   - Set or Change your Master Password
   - Open the native Settings & Topic Rules GUI window
5. Restart your browsers once (Chrome, Safari, Arc, Brave) so they pick up the local Root CA.
6. To uninstall later (requires Master Password), double-click "Uninstall DevFocus OS.command".
EOF

DMG_OUT="$DIST_DIR/DevFocus-OS-${VERSION}.dmg"
hdiutil create \
  -volname "DevFocus OS ${VERSION}" \
  -srcfolder "$DMG_STAGE" \
  -ov \
  -format UDZO \
  "$DMG_OUT"

# Clean up staging directory so macOS Spotlight does not index a duplicate DevFocus OS.app
rm -rf "$BUILD_DIR"

echo ""
echo "✓ Installer artifacts built successfully:"
ls -lh "$PKG_OUT" "$DMG_OUT"
