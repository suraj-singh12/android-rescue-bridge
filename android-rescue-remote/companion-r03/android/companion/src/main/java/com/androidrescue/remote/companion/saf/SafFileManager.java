package com.androidrescue.remote.companion.saf;

import android.content.ContentResolver;
import android.database.Cursor;
import android.net.Uri;
import android.os.Bundle;
import android.os.ParcelFileDescriptor;
import android.provider.DocumentsContract;
import android.provider.DocumentsContract.Document;
import android.provider.DocumentsContract.Root;

import com.androidrescue.remote.companion.core.CoreFileManager;

import java.io.FileNotFoundException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.json.JSONObject;

/**
 * R0.10 changes through the Storage Access Framework, only in folders the
 * owner opened for changes (write grant) and only while an approved
 * file-management window runs. Every target name is checked against the
 * folder first and after the provider answers, because providers may
 * rename silently; a mismatch is undone and reported as "exists".
 * There is no recursive delete and no access outside the granted trees.
 */
public final class SafFileManager implements CoreFileManager {
    static final String BINARY = "application/octet-stream";

    private final ContentResolver resolver;
    private final SafFileSource src;
    private final Map<String, Uri> trees;

    public SafFileManager(ContentResolver resolver, Map<String, Uri> trees) {
        this.resolver = resolver;
        this.trees = Collections.unmodifiableMap(new LinkedHashMap<>(trees));
        this.src = new SafFileSource(resolver, trees);
    }

    private static void checkName(String name) {
        if (!PathValidator.isValidName(name)) throw new IllegalArgumentException("invalid name");
    }

    private SafFileSource.Doc folder(String scope, String dir) throws Exception {
        SafFileSource.Doc d = src.resolve(scope, dir);
        if (!d.entry.dir) throw new FileNotFoundException("not a folder");
        return d;
    }

    private boolean has(SafFileSource.Doc parent, String name) {
        try {
            src.findChild(parent, name);
            return true;
        } catch (FileNotFoundException e) {
            return false;
        }
    }

    private SafFileSource.Doc parentOf(String scope, String path) throws Exception {
        List<String> seg = PathValidator.split(path);
        if (seg.isEmpty()) throw new IllegalArgumentException("invalid path");
        return folder(scope, String.join("/", seg.subList(0, seg.size() - 1)));
    }

    private static String nameOf(String path) {
        List<String> seg = PathValidator.split(path);
        return seg.get(seg.size() - 1);
    }

    private String displayName(Uri u) throws FileNotFoundException {
        try (Cursor c = resolver.query(u, new String[]{Document.COLUMN_DISPLAY_NAME}, (Bundle) null, null)) {
            if (c == null || !c.moveToFirst()) throw new FileNotFoundException("not found");
            return c.getString(0);
        }
    }

    /** Creates name in parent; undoes and refuses a provider-chosen different name. */
    private Uri create(SafFileSource.Doc parent, String mime, String name) throws Exception {
        checkName(name);
        if (has(parent, name)) throw new IllegalStateException("already exists");
        Uri u = DocumentsContract.createDocument(resolver, parent.uri(), mime, name);
        if (u == null) throw new FileNotFoundException("the storage provider refused to create the item");
        if (!name.equals(displayName(u))) {
            DocumentsContract.deleteDocument(resolver, u);
            throw new IllegalStateException("already exists");
        }
        return u;
    }

    private static long detach(ParcelFileDescriptor pfd) throws FileNotFoundException {
        if (pfd == null) throw new FileNotFoundException("cannot open");
        return pfd.detachFd();
    }

    @Override
    public long createFd(String scope, String dir, String name) throws Exception {
        Uri u = create(folder(scope, dir), BINARY, name);
        return detach(resolver.openFileDescriptor(u, "w"));
    }

    @Override
    public long appendFd(String scope, String path) throws Exception {
        SafFileSource.Doc d = src.resolve(scope, path);
        if (d.entry.dir) throw new IllegalArgumentException("is a folder");
        return detach(resolver.openFileDescriptor(d.uri(), "wa"));
    }

    @Override
    public void mkdir(String scope, String dir, String name) throws Exception {
        create(folder(scope, dir), Document.MIME_TYPE_DIR, name);
    }

    private Uri renameTo(Uri u, String name) throws Exception {
        Uri r = DocumentsContract.renameDocument(resolver, u, name);
        Uri now = r != null ? r : u;
        if (!name.equals(displayName(now))) throw new IllegalStateException("the storage provider changed the name");
        return now;
    }

    @Override
    public void rename(String scope, String path, String name) throws Exception {
        checkName(name);
        SafFileSource.Doc d = src.resolve(scope, path);
        if (has(parentOf(scope, path), name)) throw new IllegalStateException("already exists");
        renameTo(d.uri(), name);
    }

    @Override
    public void move(String scope, String path, String dstScope, String dstDir, String name) throws Exception {
        checkName(name);
        SafFileSource.Doc d = src.resolve(scope, path);
        SafFileSource.Doc parent = parentOf(scope, path);
        SafFileSource.Doc target = folder(dstScope, dstDir);
        if (has(target, name)) throw new IllegalStateException("already exists");
        if (!name.equals(nameOf(path))) {
            // A new name (the original is taken there): never risk a clash
            // inside the provider; copy, verify the size, then delete.
            if (d.entry.dir) throw new IllegalStateException("already exists");
            streamCopy(d, target, name);
            DocumentsContract.deleteDocument(resolver, d.uri());
            return;
        }
        Uri moved = null;
        try {
            moved = DocumentsContract.moveDocument(resolver, d.uri(), parent.uri(), target.uri());
        } catch (UnsupportedOperationException | IllegalArgumentException | SecurityException e) {
            moved = null;
        }
        if (moved == null) {
            // Providers without move: copy a single file, verify, then delete the source.
            if (d.entry.dir) throw new UnsupportedOperationException("this storage cannot move folders");
            streamCopy(d, target, name);
            DocumentsContract.deleteDocument(resolver, d.uri());
        }
    }

    @Override
    public void copy(String scope, String path, String dstScope, String dstDir, String name) throws Exception {
        checkName(name);
        SafFileSource.Doc d = src.resolve(scope, path);
        if (d.entry.dir) throw new UnsupportedOperationException("copy files one by one");
        SafFileSource.Doc target = folder(dstScope, dstDir);
        if (has(target, name)) throw new IllegalStateException("already exists");
        streamCopy(d, target, name);
    }

    private void streamCopy(SafFileSource.Doc from, SafFileSource.Doc target, String name) throws Exception {
        Uri out = create(target, BINARY, name);
        long copied = 0;
        try (InputStream in = resolver.openInputStream(from.uri()); OutputStream o = resolver.openOutputStream(out, "w")) {
            if (in == null || o == null) throw new FileNotFoundException("cannot copy");
            byte[] buf = new byte[256 * 1024];
            int n;
            while ((n = in.read(buf)) > 0) {
                o.write(buf, 0, n);
                copied += n;
            }
        } catch (Exception e) {
            DocumentsContract.deleteDocument(resolver, out);
            throw e;
        }
        if (from.entry.size > 0 && copied != from.entry.size) {
            DocumentsContract.deleteDocument(resolver, out);
            throw new IllegalStateException("copy incomplete");
        }
    }

    @Override
    public void remove(String scope, String path) throws Exception {
        SafFileSource.Doc d = src.resolve(scope, path);
        if (d.entry.dir) throw new IllegalArgumentException("is a folder");
        DocumentsContract.deleteDocument(resolver, d.uri());
    }

    @Override
    public String spaceJSON(String scope) throws Exception {
        long[] s = space(resolver, trees.get(scope));
        return new JSONObject().put("free", s[0]).put("total", s[1]).toString();
    }

    /** Free and total bytes of the storage root holding tree, or -1. */
    public static long[] space(ContentResolver resolver, Uri tree) {
        long[] out = {-1, -1};
        if (tree == null) return out;
        String treeId;
        try { treeId = DocumentsContract.getTreeDocumentId(tree); } catch (RuntimeException e) { return out; }
        String[] cols = {Root.COLUMN_DOCUMENT_ID, Root.COLUMN_AVAILABLE_BYTES, Root.COLUMN_CAPACITY_BYTES};
        int best = -1;
        try (Cursor c = resolver.query(DocumentsContract.buildRootsUri(tree.getAuthority()), cols, (Bundle) null, null)) {
            if (c == null) return out;
            while (c.moveToNext()) {
                String id = c.isNull(0) ? null : c.getString(0);
                if (id == null || !treeId.startsWith(id) || id.length() <= best) continue;
                best = id.length();
                out[0] = c.isNull(1) ? -1 : c.getLong(1);
                out[1] = c.isNull(2) ? -1 : c.getLong(2);
            }
        } catch (RuntimeException e) {
            return new long[]{-1, -1};
        }
        return out;
    }
}
