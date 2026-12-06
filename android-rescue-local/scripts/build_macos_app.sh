#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/dist/Android Rescue Local.app}"
APP="$OUT/Contents"
rm -rf "$OUT"
mkdir -p "$APP/MacOS" "$APP/Resources"
cp -R "$ROOT/rescue_app" "$ROOT/android_rescue.py" "$ROOT/android-rescue.command" "$ROOT/ANDROID_RESCUE_README.md" "$ROOT/ARCHITECTURE.md" "$ROOT/docs" "$APP/Resources/"
cat > "$APP/MacOS/Android Rescue Local" <<'LAUNCH'
#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../Resources"
exec /usr/bin/python3 -m rescue_app.webapp
LAUNCH
chmod +x "$APP/MacOS/Android Rescue Local"
cat > "$APP/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Android Rescue Local</string>
<key>CFBundleDisplayName</key><string>Android Rescue Local</string>
<key>CFBundleIdentifier</key><string>local.androidrescue.operator</string>
<key>CFBundleVersion</key><string>3.0.0</string>
<key>CFBundleShortVersionString</key><string>3.0.0</string>
<key>CFBundleExecutable</key><string>Android Rescue Local</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
echo "Built unsigned local app bundle: $OUT"
echo "Install prerequisite: adb on PATH (for example: brew install android-platform-tools). Optional: scrcpy."
