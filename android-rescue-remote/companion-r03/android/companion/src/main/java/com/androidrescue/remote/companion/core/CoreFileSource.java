package com.androidrescue.remote.companion.core;

/** Mirrors com.androidrescue.core.mobile.FileSource. Called on Go threads. */
public interface CoreFileSource {
    String listJSON(String scope, String path) throws Exception;

    String statJSON(String scope, String path) throws Exception;

    /** Returns a detached, read-only fd; the core takes ownership. */
    long openFd(String scope, String path) throws Exception;
}
