#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/dist/Android Rescue Local.app}"
if [ -e "$OUT" ] && [[ "$OUT" != *.app ]]; then
  echo "Refusing to overwrite non-app-bundle path: $OUT" >&2
  exit 2
fi
APP="$OUT/Contents"
rm -rf "$OUT"
mkdir -p "$APP/MacOS" "$APP/Resources"
cp -R "$ROOT/rescue_app" "$ROOT/android_rescue.py" "$ROOT/android-rescue.command" "$ROOT/ANDROID_RESCUE_README.md" "$ROOT/ARCHITECTURE.md" "$ROOT/docs" "$APP/Resources/"
cat > "$APP/MacOS/Android Rescue Local" <<'LAUNCH'
#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../Resources"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
PYTHON_BIN="$(command -v python3 || true)"
if [ -z "$PYTHON_BIN" ] && [ -x /usr/bin/python3 ]; then PYTHON_BIN=/usr/bin/python3; fi
if [ -z "$PYTHON_BIN" ]; then echo "Python 3 is required" >&2; exit 1; fi
exec "$PYTHON_BIN" -m rescue_app.webapp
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
