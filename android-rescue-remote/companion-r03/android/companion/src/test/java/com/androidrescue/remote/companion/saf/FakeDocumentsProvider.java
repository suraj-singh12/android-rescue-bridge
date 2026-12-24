package com.androidrescue.remote.companion.saf;

import android.Manifest;
import android.content.pm.ProviderInfo;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.os.CancellationSignal;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract.Document;
import android.provider.DocumentsProvider;

import java.io.File;
import java.io.FileNotFoundException;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.robolectric.Robolectric;

/** In-memory DocumentsProvider with synthetic data for SafFileSource tests. */
public class FakeDocumentsProvider extends DocumentsProvider {
    public static final String AUTHORITY = "test.fake.documents";

    static final class Node {
        final String id, name, mime, parent;
        final long size, mtime;
        final byte[] content;

        Node(String id, String parent, String name, String mime, byte[] content, long mtime) {
            this.id = id;
            this.parent = parent;
            this.name = name;
            this.mime = mime;
            this.content = content;
            this.size = content == null ? 0 : content.length;
            this.mtime = mtime;
        }
    }

    static final Map<String, Node> NODES = new LinkedHashMap<>();
    static File tmpDir;

    static void dir(String id, String parent, String name) {
        NODES.put(id, new Node(id, parent, name, Document.MIME_TYPE_DIR, null, 1700000000000L));
    }

    static void file(String id, String parent, String name, String text) {
        NODES.put(id, new Node(id, parent, name, "image/jpeg", text.getBytes(StandardCharsets.UTF_8), 1700000001234L));
    }

    /** Builds the synthetic tree and registers the provider. */
    public static void install(File tmp) {
        tmpDir = tmp;
        NODES.clear();
        dir("root", null, "DCIM");
        dir("cam", "root", "Camera");
        file("img1", "cam", "IMG_1.jpg", "hello");
        file("img2", "cam", "IMG_2.jpg", "world!");
        file("evil", "root", "a/b", "x");          // name with slash: unlisted, unreachable
        file("dots", "root", "..", "x");           // provider-supplied ".."
        file("note", "root", "notes.txt", "synthetic");
        dir("other", null, "Secret");              // NOT in any granted tree
        file("secret", "other", "secret.txt", "do not leak");
        ProviderInfo info = new ProviderInfo();
        info.authority = AUTHORITY;
        info.exported = true;
        info.grantUriPermissions = true;
        info.readPermission = Manifest.permission.MANAGE_DOCUMENTS;
        info.writePermission = Manifest.permission.MANAGE_DOCUMENTS;
        Robolectric.buildContentProvider(FakeDocumentsProvider.class).create(info);
    }

    private static final String[] COLS = {Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME,
            Document.COLUMN_MIME_TYPE, Document.COLUMN_SIZE, Document.COLUMN_LAST_MODIFIED, Document.COLUMN_FLAGS};

    private static void addRow(MatrixCursor c, Node n) {
        c.newRow().add(Document.COLUMN_DOCUMENT_ID, n.id).add(Document.COLUMN_DISPLAY_NAME, n.name)
                .add(Document.COLUMN_MIME_TYPE, n.mime).add(Document.COLUMN_SIZE, n.content == null ? null : n.size)
                .add(Document.COLUMN_LAST_MODIFIED, n.mtime).add(Document.COLUMN_FLAGS, 0);
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Cursor queryRoots(String[] projection) {
        return new MatrixCursor(new String[]{"root_id"});
    }

    @Override
    public Cursor queryDocument(String documentId, String[] projection) throws FileNotFoundException {
        Node n = NODES.get(documentId);
        if (n == null) throw new FileNotFoundException(documentId);
        MatrixCursor c = new MatrixCursor(projection != null ? projection : COLS);
        addRow(c, n);
        return c;
    }

    @Override
    public Cursor queryChildDocuments(String parentDocumentId, String[] projection, String sortOrder) {
        MatrixCursor c = new MatrixCursor(projection != null ? projection : COLS);
        List<Node> kids = new ArrayList<>();
        for (Node n : NODES.values()) if (parentDocumentId.equals(n.parent)) kids.add(n);
        for (Node n : kids) addRow(c, n);
        return c;
    }

    @Override
    public boolean isChildDocument(String parentDocumentId, String documentId) {
        Node n = NODES.get(documentId);
        while (n != null && n.parent != null) {
            if (n.parent.equals(parentDocumentId)) return true;
            n = NODES.get(n.parent);
        }
        return false;
    }

    @Override
    public ParcelFileDescriptor openDocument(String documentId, String mode, CancellationSignal signal)
            throws FileNotFoundException {
        Node n = NODES.get(documentId);
        if (n == null || n.content == null) throw new FileNotFoundException(documentId);
        if (!"r".equals(mode)) throw new SecurityException("read-only provider, mode " + mode);
        File f = new File(tmpDir, documentId);
        try (FileOutputStream out = new FileOutputStream(f)) {
            out.write(n.content);
        } catch (IOException e) {
            throw new FileNotFoundException(e.toString());
        }
        return ParcelFileDescriptor.open(f, ParcelFileDescriptor.MODE_READ_ONLY);
    }
}
