package com.androidrescue.remote.companion.saf;

import android.content.ContentResolver;
import android.database.Cursor;
import android.net.Uri;
import android.os.Bundle;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract;
import android.provider.DocumentsContract.Document;

import com.androidrescue.remote.companion.core.CoreFileSource;

import java.io.FileNotFoundException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * FileSource over the Storage Access Framework. Only the owner-picked trees
 * are reachable; paths are resolved by walking children by display name,
 * one validated segment at a time. Called on Go threads (ContentResolver is
 * thread-safe). Read-only.
 *
 * If a provider returns several children with the same display name, the
 * first one in provider order is used (SAF allows duplicates, paths cannot
 * express them).
 */
public final class SafFileSource implements CoreFileSource {
    static final String[] PROJECTION = {
            Document.COLUMN_DOCUMENT_ID,
            Document.COLUMN_DISPLAY_NAME,
            Document.COLUMN_MIME_TYPE,
            Document.COLUMN_SIZE,
            Document.COLUMN_LAST_MODIFIED,
    };

    private final ContentResolver resolver;
    private final Map<String, Uri> trees;

    /** @param trees scope name to tree Uri (from ACTION_OPEN_DOCUMENT_TREE) */
    public SafFileSource(ContentResolver resolver, Map<String, Uri> trees) {
        this.resolver = resolver;
        this.trees = Collections.unmodifiableMap(new LinkedHashMap<>(trees));
    }

    /** A resolved document inside a tree. */
    static final class Doc {
        final Uri tree;
        final String documentId;
        final Entry entry;

        Doc(Uri tree, String documentId, Entry entry) {
            this.tree = tree;
            this.documentId = documentId;
            this.entry = entry;
        }

        Uri uri() {
            return DocumentsContract.buildDocumentUriUsingTree(tree, documentId);
        }
    }

    @Override
    public String listJSON(String scope, String path) throws Exception {
        Doc d = resolve(scope, path);
        if (!d.entry.dir) throw new IllegalArgumentException("not a folder");
        List<Entry> out = new ArrayList<>();
        Uri children = DocumentsContract.buildChildDocumentsUriUsingTree(d.tree, d.documentId);
        try (Cursor c = resolver.query(children, PROJECTION, (Bundle) null, null)) {
            if (c == null) throw new FileNotFoundException("cannot list folder");
            while (c.moveToNext()) {
                Entry e = entryFromRow(c, null);
                // Names that cannot be addressed by a path are not listed.
                if (e != null && PathValidator.isValidName(e.name)) out.add(e);
            }
        }
        Collections.sort(out, (a, b) -> a.name.compareTo(b.name));
        return Entry.listToJson(out);
    }

    @Override
    public String statJSON(String scope, String path) throws Exception {
        return resolve(scope, path).entry.toJson();
    }

    @Override
    public long openFd(String scope, String path) throws Exception {
        // detachFd(): the core owns and closes the raw fd from now on.
        return openReadOnly(scope, path).detachFd();
    }

    /** Resolves and opens read-only (separate from detachFd so it is host-testable). */
    ParcelFileDescriptor openReadOnly(String scope, String path) throws Exception {
        Doc d = resolve(scope, path);
        if (d.entry.dir) throw new IllegalArgumentException("is a folder");
        ParcelFileDescriptor pfd = resolver.openFileDescriptor(d.uri(), "r");
        if (pfd == null) throw new FileNotFoundException("cannot open file");
        return pfd;
    }

    /** Resolves scope + relative path to a document, or throws. */
    Doc resolve(String scope, String path) throws Exception {
        PathValidator.checkScope(scope);
        List<String> segments = PathValidator.split(path);
        Uri tree = trees.get(scope);
        if (tree == null) throw new IllegalArgumentException("unknown scope");

        String rootId = DocumentsContract.getTreeDocumentId(tree);
        Doc cur = queryDoc(tree, rootId, scope);
        for (String seg : segments) {
            if (!cur.entry.dir) throw new FileNotFoundException("not found");
            cur = findChild(cur, seg);
        }
        return cur;
    }

    private Doc queryDoc(Uri tree, String documentId, String nameOverride) throws FileNotFoundException {
        Uri uri = DocumentsContract.buildDocumentUriUsingTree(tree, documentId);
        try (Cursor c = resolver.query(uri, PROJECTION, (Bundle) null, null)) {
            if (c == null || !c.moveToFirst()) throw new FileNotFoundException("not found");
            Entry e = entryFromRow(c, nameOverride);
            if (e == null) throw new FileNotFoundException("not found");
            return new Doc(tree, documentId, e);
        }
    }

    private Doc findChild(Doc parent, String name) throws FileNotFoundException {
        Uri children = DocumentsContract.buildChildDocumentsUriUsingTree(parent.tree, parent.documentId);
        try (Cursor c = resolver.query(children, PROJECTION, (Bundle) null, null)) {
            if (c == null) throw new FileNotFoundException("not found");
            int idCol = c.getColumnIndex(Document.COLUMN_DOCUMENT_ID);
            int nameCol = c.getColumnIndex(Document.COLUMN_DISPLAY_NAME);
            if (idCol < 0 || nameCol < 0) throw new FileNotFoundException("provider columns missing");
            while (c.moveToNext()) {
                if (name.equals(c.getString(nameCol))) {
                    Entry e = entryFromRow(c, null);
                    String id = c.getString(idCol);
                    if (e == null || id == null) break;
                    return new Doc(parent.tree, id, e);
                }
            }
        }
        throw new FileNotFoundException("not found");
    }

    private static Entry entryFromRow(Cursor c, String nameOverride) {
        int nameCol = c.getColumnIndex(Document.COLUMN_DISPLAY_NAME);
        int mimeCol = c.getColumnIndex(Document.COLUMN_MIME_TYPE);
        int sizeCol = c.getColumnIndex(Document.COLUMN_SIZE);
        int mtimeCol = c.getColumnIndex(Document.COLUMN_LAST_MODIFIED);
        String name = nameOverride != null ? nameOverride : (nameCol >= 0 ? c.getString(nameCol) : null);
        if (name == null) return null;
        String mime = mimeCol >= 0 ? c.getString(mimeCol) : null;
        boolean dir = Document.MIME_TYPE_DIR.equals(mime);
        long size = sizeCol >= 0 && !c.isNull(sizeCol) ? c.getLong(sizeCol) : 0;
        long mtime = mtimeCol >= 0 && !c.isNull(mtimeCol) ? c.getLong(mtimeCol) : 0;
        return new Entry(name, dir, size, mtime);
    }
}
