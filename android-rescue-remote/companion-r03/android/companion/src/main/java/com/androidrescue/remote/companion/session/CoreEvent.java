package com.androidrescue.remote.companion.session;

import org.json.JSONException;
import org.json.JSONObject;

/** Parsed Listener.OnEvent JSON (see r03/spec/mobile_api.go). */
public final class CoreEvent {
    public final String type;
    public final String state;
    public final String path;
    public final String reason;
    public final long bytesServed;
    public final String file;
    public final String msg;
    /** Only for the optional, forward-compatible {"type":"approval_closed","request_id":N}. */
    public final long requestId;

    private CoreEvent(JSONObject o) {
        type = o.optString("type", "");
        state = o.optString("state", "");
        path = o.optString("path", "");
        reason = o.optString("reason", "");
        bytesServed = o.optLong("bytes_served", -1);
        file = o.optString("file", "");
        msg = o.optString("msg", "");
        requestId = o.optLong("request_id", -1);
    }

    /** Returns null for malformed JSON. */
    public static CoreEvent parse(String json) {
        if (json == null) return null;
        try {
            return new CoreEvent(new JSONObject(json));
        } catch (JSONException e) {
            return null;
        }
    }
}
