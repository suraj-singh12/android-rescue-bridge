#!/bin/bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/dist/Android Rescue Local.app}"
if [[ "$OUT" != *.app ]] || [ -e "$OUT" ] || [ -L "$OUT" ]; then
  echo "Use a new .app path: $OUT" >&2
  exit 2
fi
VERSION="$(python3 -B "$ROOT/scripts/release.py" version)"
mkdir -p "$(dirname "$OUT")"
STAGE="$(mktemp -d "$(dirname "$OUT")/.android-rescue-build.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT
APP="$STAGE/Contents"
mkdir -p "$APP/MacOS" "$APP/Resources"
python3 -B "$ROOT/scripts/release.py" stage "$APP/Resources"
cat > "$APP/MacOS/Android Rescue Local" <<'LAUNCH'
#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../Resources"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"
PYTHON_BIN=""
for candidate in "$(command -v python3 || true)" /usr/bin/python3; do
  if [ -n "$candidate" ] && [ -x "$candidate" ] && "$candidate" -c 'import sys; raise SystemExit(sys.version_info < (3, 9))' 2>/dev/null; then
    PYTHON_BIN="$candidate"
    break
  fi
done
if [ -z "$PYTHON_BIN" ]; then echo "Python 3.9 or newer is required" >&2; exit 1; fi
exec "$PYTHON_BIN" -m rescue_app.webapp
LAUNCH
chmod +x "$APP/MacOS/Android Rescue Local"
cat > "$APP/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleName</key><string>Android Rescue Local</string>
<key>CFBundleDisplayName</key><string>Android Rescue Local</string>
<key>CFBundleIdentifier</key><string>local.androidrescue.operator</string>
<key>CFBundleVersion</key><string>${VERSION}</string>
<key>CFBundleShortVersionString</key><string>${VERSION}</string>
<key>CFBundleExecutable</key><string>Android Rescue Local</string>
<key>LSMinimumSystemVersion</key><string>13.0</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
mkdir "$OUT"
mv "$APP" "$OUT/Contents"
echo "Built unsigned local app bundle: $OUT"
echo "Install prerequisite: adb on PATH (for example: brew install --cask android-platform-tools). Optional: scrcpy."
