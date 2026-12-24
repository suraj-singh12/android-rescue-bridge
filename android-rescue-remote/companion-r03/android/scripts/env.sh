# Shared build environment for the Android Rescue Companion (R0.3).
# Source it: . scripts/env.sh   (every variable can be overridden beforehand)
R03_ROOT="${R03_ROOT:-/projects/sandbox/r03}"
export JAVA_HOME="${JAVA_HOME_OVERRIDE:-/root/.local/share/mise/installs/java/corretto-21}"
export ANDROID_HOME="${ANDROID_HOME:-$R03_ROOT/android-sdk}"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export ANDROID_NDK_VERSION="${ANDROID_NDK_VERSION:-27.2.12479018}"
export ANDROID_NDK_HOME="${ANDROID_NDK_HOME:-$ANDROID_HOME/ndk/$ANDROID_NDK_VERSION}"
export ANDROID_USER_HOME="${ANDROID_USER_HOME:-$R03_ROOT/.android}"
export GRADLE_USER_HOME="${GRADLE_USER_HOME:-$R03_ROOT/.gradle}"
export GOBIN="${GOBIN:-$R03_ROOT/tools/bin}"
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"
export PATH="$GOBIN:$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/build-tools/36.0.0:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
# gomobile pinned to the last golang.org/x/mobile commit whose go.mod still
# accepts Go 1.25 (the next commit, b994778, raises the go directive to 1.26.0).
export GOMOBILE_VERSION="${GOMOBILE_VERSION:-v0.0.0-20260821151724-5c0595f4cdbb}"
