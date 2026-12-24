package com.androidrescue.remote.companion.core;

/** Process-wide access to the core; tests install a fake before use. */
public final class Core {
    private static volatile CoreBridge instance;

    private Core() {}

    public static CoreBridge get() {
        CoreBridge b = instance;
        if (b == null) {
            synchronized (Core.class) {
                if (instance == null) instance = new GomobileCoreBridge();
                b = instance;
            }
        }
        return b;
    }

    /** For tests (Robolectric cannot load the native core). Pass null to reset. */
    public static void setForTesting(CoreBridge bridge) {
        instance = bridge;
    }
}
