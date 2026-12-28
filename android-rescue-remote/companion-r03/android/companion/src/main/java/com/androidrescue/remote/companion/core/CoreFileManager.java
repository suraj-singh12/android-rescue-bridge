package com.androidrescue.remote.companion.core;

/**
 * Mirrors com.androidrescue.core.mobile.FileManager (R0.10). Given to the
 * core only for a file-management window the owner approved on this phone.
 * Called on Go threads; names are single components validated by the core.
 */
public interface CoreFileManager {
    /** Creates dir/name (fails if it exists) and returns a detached, writable fd. */
    long createFd(String scope, String dir, String name) throws Exception;

    /** Opens an existing file for appending (upload resume); detached fd. */
    long appendFd(String scope, String path) throws Exception;

    void mkdir(String scope, String dir, String name) throws Exception;

    void rename(String scope, String path, String name) throws Exception;

    void move(String scope, String path, String dstScope, String dstDir, String name) throws Exception;

    void copy(String scope, String path, String dstScope, String dstDir, String name) throws Exception;

    /** Deletes one file; the core uses it only for its own unfinished upload parts. */
    void remove(String scope, String path) throws Exception;

    /** {"free":bytes,"total":bytes} for the storage behind scope. */
    String spaceJSON(String scope) throws Exception;
}
