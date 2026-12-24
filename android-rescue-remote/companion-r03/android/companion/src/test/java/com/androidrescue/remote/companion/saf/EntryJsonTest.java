package com.androidrescue.remote.companion.saf;

import static org.junit.Assert.assertEquals;

import java.util.Arrays;
import java.util.Collections;

import org.junit.Test;

public class EntryJsonTest {
    @Test
    public void contractShape() {
        assertEquals("{\"name\":\"IMG_1.jpg\",\"dir\":false,\"size\":123,\"mtime\":1700000000000}",
                new Entry("IMG_1.jpg", false, 123, 1700000000000L).toJson());
    }

    @Test
    public void folderSizeIsZeroAndNegativesClamped() {
        assertEquals("{\"name\":\"Camera\",\"dir\":true,\"size\":0,\"mtime\":0}",
                new Entry("Camera", true, 4096, -5).toJson());
        assertEquals("{\"name\":\"x\",\"dir\":false,\"size\":0,\"mtime\":0}", new Entry("x", false, -1, 0).toJson());
    }

    @Test
    public void largeValuesStayExact() {
        assertEquals("{\"name\":\"big.mkv\",\"dir\":false,\"size\":9007199254740993,\"mtime\":253402300799999}",
                new Entry("big.mkv", false, 9007199254740993L, 253402300799999L).toJson());
    }

    @Test
    public void escaping() {
        assertEquals("{\"name\":\"a\\\"b\\\\c\\n\\t\\u0001\\u2028é\",\"dir\":false,\"size\":1,\"mtime\":2}",
                new Entry("a\"b\\c\n\t\u0001\u2028é", false, 1, 2).toJson());
    }

    @Test
    public void lists() {
        assertEquals("[]", Entry.listToJson(Collections.emptyList()));
        assertEquals("[{\"name\":\"a\",\"dir\":true,\"size\":0,\"mtime\":1},{\"name\":\"b\",\"dir\":false,\"size\":2,\"mtime\":3}]",
                Entry.listToJson(Arrays.asList(new Entry("a", true, 0, 1), new Entry("b", false, 2, 3))));
    }
}
