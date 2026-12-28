package com.androidrescue.remote.companion.saf;

import android.Manifest;
import android.content.pm.ProviderInfo;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.os.CancellationSignal;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract.Document;
import android.provider.DocumentsContract.Root;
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

/**
 * In-memory DocumentsProvider with synthetic data for SAF tests. File
 * contents live in a temporary folder so writes (R0.10) are visible to
 * later reads. Like real providers, creating a name that exists yields a
 * different, suffixed name ("x (1)"), which SafFileManager must detect.
 */
public class FakeDocumentsProvider extends DocumentsProvider {
    public static final String AUTHORITY = "test.fake.documents";

    static final class Node {
        final String id, mime;
        String name, parent;
        final long mtime;

        Node(String id, String parent, String name, String mime, long mtime) {
            this.id = id;
            this.parent = parent;
            this.name = name;
            this.mime = mime;
            this.mtime = mtime;
        }

        boolean dir() { return Document.MIME_TYPE_DIR.equals(mime); }
    }

    static final Map<String, Node> NODES = new LinkedHashMap<>();
    static File tmpDir;
    static int next;
    /** Free bytes reported for the root (R0.10 storage display). */
    public static long freeBytes = 5L << 30;
    /** Like case-insensitive providers: every new item gets another name. */
    public static boolean renameEveryCreate;

    static File data(String id) { return new File(tmpDir, "doc-" + id); }

    static void dir(String id, String parent, String name) {
        NODES.put(id, new Node(id, parent, name, Document.MIME_TYPE_DIR, 1700000000000L));
    }

    static void file(String id, String parent, String name, String text) {
        NODES.put(id, new Node(id, parent, name, "image/jpeg", 1700000001234L));
        try (FileOutputStream out = new FileOutputStream(data(id))) {
            out.write(text.getBytes(StandardCharsets.UTF_8));
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Builds the synthetic tree and registers the provider. */
    public static void install(File tmp) {
        tmpDir = tmp;
        renameEveryCreate = false;
        NODES.clear();
        next = 0;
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

    /** Reads a document's bytes (tests). */
    public static String text(String parentId, String name) {
        for (Node n : NODES.values()) {
            if (parentId.equals(n.parent) && name.equals(n.name)) {
                try { return new String(java.nio.file.Files.readAllBytes(data(n.id).toPath()), StandardCharsets.UTF_8); }
                catch (IOException e) { return null; }
            }
        }
        return null;
    }

    /** Ids of the children of parent with name (tests). */
    public static List<String> named(String parentId, String name) {
        List<String> out = new ArrayList<>();
        for (Node n : NODES.values()) if (parentId.equals(n.parent) && name.equals(n.name)) out.add(n.id);
        return out;
    }

    private static final String[] COLS = {Document.COLUMN_DOCUMENT_ID, Document.COLUMN_DISPLAY_NAME,
            Document.COLUMN_MIME_TYPE, Document.COLUMN_SIZE, Document.COLUMN_LAST_MODIFIED, Document.COLUMN_FLAGS};

    private static void addRow(MatrixCursor c, Node n) {
        int flags = Document.FLAG_SUPPORTS_WRITE | Document.FLAG_SUPPORTS_DELETE | Document.FLAG_SUPPORTS_RENAME | Document.FLAG_SUPPORTS_MOVE;
        if (n.dir()) flags |= Document.FLAG_DIR_SUPPORTS_CREATE;
        c.newRow().add(Document.COLUMN_DOCUMENT_ID, n.id).add(Document.COLUMN_DISPLAY_NAME, n.name)
                .add(Document.COLUMN_MIME_TYPE, n.mime).add(Document.COLUMN_SIZE, n.dir() ? null : data(n.id).length())
                .add(Document.COLUMN_LAST_MODIFIED, n.mtime).add(Document.COLUMN_FLAGS, flags);
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public Cursor queryRoots(String[] projection) {
        MatrixCursor c = new MatrixCursor(projection != null ? projection
                : new String[]{Root.COLUMN_ROOT_ID, Root.COLUMN_DOCUMENT_ID, Root.COLUMN_AVAILABLE_BYTES, Root.COLUMN_CAPACITY_BYTES});
        c.newRow().add(Root.COLUMN_ROOT_ID, "fake").add(Root.COLUMN_DOCUMENT_ID, "root")
                .add(Root.COLUMN_AVAILABLE_BYTES, freeBytes).add(Root.COLUMN_CAPACITY_BYTES, 64L << 30);
        return c;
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
        if (n == null || n.dir()) throw new FileNotFoundException(documentId);
        return ParcelFileDescriptor.open(data(documentId), ParcelFileDescriptor.parseMode(mode));
    }

    private String unique(String parent, String name) {
        String cand = name;
        for (int i = 1; !named(parent, cand).isEmpty(); i++) cand = name + " (" + i + ")";
        return cand;
    }

    @Override
    public String createDocument(String parentDocumentId, String mimeType, String displayName) throws FileNotFoundException {
        Node p = NODES.get(parentDocumentId);
        if (p == null || !p.dir()) throw new FileNotFoundException(parentDocumentId);
        String id = "new" + (++next);
        String name = renameEveryCreate ? displayName + " (1)" : unique(parentDocumentId, displayName);
        NODES.put(id, new Node(id, parentDocumentId, name, mimeType, 1700000009999L));
        if (!Document.MIME_TYPE_DIR.equals(mimeType)) {
            try { new FileOutputStream(data(id)).close(); } catch (IOException e) { throw new FileNotFoundException(e.toString()); }
        }
        return id;
    }

    @Override
    public String renameDocument(String documentId, String displayName) throws FileNotFoundException {
        Node n = NODES.get(documentId);
        if (n == null) throw new FileNotFoundException(documentId);
        n.name = unique(n.parent, displayName);
        return null; // id unchanged
    }

    @Override
    public void deleteDocument(String documentId) throws FileNotFoundException {
        if (NODES.remove(documentId) == null) throw new FileNotFoundException(documentId);
        data(documentId).delete();
    }

    @Override
    public String moveDocument(String sourceDocumentId, String sourceParentDocumentId, String targetParentDocumentId)
            throws FileNotFoundException {
        Node n = NODES.get(sourceDocumentId);
        if (n == null || !sourceParentDocumentId.equals(n.parent) || NODES.get(targetParentDocumentId) == null) {
            throw new FileNotFoundException(sourceDocumentId);
        }
        String name = unique(targetParentDocumentId, n.name);
        n.parent = targetParentDocumentId;
        n.name = name;
        return sourceDocumentId;
    }
}
