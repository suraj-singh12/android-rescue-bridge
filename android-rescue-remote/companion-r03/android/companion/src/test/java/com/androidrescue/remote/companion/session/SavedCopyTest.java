package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.RobolectricTestRunner;

/** R0.9: the saved-copy notice the Mac sends after a preventive copy (org.json needs Robolectric). */
@RunWith(RobolectricTestRunner.class)
public class SavedCopyTest {
    @Test public void parsesNotice() {
        PersistentStore.SavedCopy sc = PersistentStore.savedCopy(
                "{\"cursor\":3,\"saved\":{\"at\":1798400000000,\"files\":12,\"bytes\":3456,\"complete\":true,\"versions\":true}}");
        assertEquals(1798400000000L, sc.at);
        assertEquals(12, sc.files);
        assertEquals(3456, sc.bytes);
        assertTrue(sc.complete);
        assertTrue(sc.versions);
        assertFalse(sc.offMac);
    }

    @Test public void missingOrDamagedIsNull() {
        assertNull(PersistentStore.savedCopy("{}"));
        assertNull(PersistentStore.savedCopy("{\"saved\":{\"files\":3}}"));
        assertNull(PersistentStore.savedCopy("not json"));
    }

    @Test public void negativeCountsClamped() {
        PersistentStore.SavedCopy sc = PersistentStore.savedCopy("{\"saved\":{\"at\":5,\"files\":-4,\"bytes\":-9}}");
        assertEquals(0, sc.files);
        assertEquals(0, sc.bytes);
    }
}
