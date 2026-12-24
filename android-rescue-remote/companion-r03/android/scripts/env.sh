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
# R0.4: core/go.mod requires Go 1.26 ("toolchain go1.26.12"); Go 1.25 is out
# of support and its standard library had 42 reachable vulnerabilities
# (docs/SECURITY_REVIEW_R04.md SR-12). "auto" lets an older go download the
# pinned toolchain; set GOTOOLCHAIN=local with go1.26.12 first on PATH offline.
export GOTOOLCHAIN="${GOTOOLCHAIN:-auto}"
export PATH="$GOBIN:$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/build-tools/36.0.0:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
# gomobile pinned to the R0.3 commit (go.mod accepts Go 1.25 and newer); R0.4
# builds it with Go 1.26.12 unchanged to keep the bind step identical.
export GOMOBILE_VERSION="${GOMOBILE_VERSION:-v0.0.0-20260821151724-5c0595f4cdbb}"
