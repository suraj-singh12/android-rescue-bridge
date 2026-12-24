# gomobile: Java classes are called from native code via JNI; keep them all.
-keep class go.** { *; }
-keep class com.androidrescue.core.** { *; }
# Our adapters that implement the gomobile FileSource/Listener interfaces
# are invoked from Go through JNI.
-keep class com.androidrescue.remote.companion.core.GomobileCoreBridge** { *; }
-keepclasseswithmembernames class * { native <methods>; }
