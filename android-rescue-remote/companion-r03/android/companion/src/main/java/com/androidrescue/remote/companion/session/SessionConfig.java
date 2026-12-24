package com.androidrescue.remote.companion.session;

import com.androidrescue.remote.companion.saf.PathValidator;
import com.androidrescue.remote.companion.util.Json;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Set;

/**
 * Builds the NewSession configJSON of the core contract (pure Java):
 * {"scopes":[..],"ttl_seconds":N,"relay_url":"","relay_token":"","stun":[..],"p2p":true}
 * plus "demo":true only when requested (stub core, debug builds).
 */
public final class SessionConfig {
    public static final int[] TTL_CHOICES_MINUTES = {15, 30, 60};
    public static final List<String> DEFAULT_STUN =
            Collections.unmodifiableList(Arrays.asList("stun:stun.cloudflare.com:3478"));

    public final List<String> scopes;
    public final int ttlSeconds;
    public final String relayUrl;
    public final String relayToken;
    public final List<String> stun;
    public final boolean p2p;
    public final boolean demo;
    /** Debug builds only: plain ws:// to loopback, emulator host or a private LAN IPv4 relay. */
    public final boolean allowLoopbackWs;

    private SessionConfig(Builder b) {
        this.scopes = Collections.unmodifiableList(new ArrayList<>(b.scopes));
        this.ttlSeconds = b.ttlSeconds;
        this.relayUrl = b.relayUrl == null ? "" : b.relayUrl.trim();
        this.relayToken = this.relayUrl.isEmpty() || b.relayToken == null ? "" : b.relayToken.trim();
        this.stun = Collections.unmodifiableList(new ArrayList<>(b.stun));
        this.p2p = b.p2p;
        this.demo = b.demo;
        this.allowLoopbackWs = b.allowLoopbackWs;
    }

    public static final class Builder {
        private final List<String> scopes = new ArrayList<>();
        private int ttlSeconds = 30 * 60;
        private String relayUrl = "";
        private String relayToken = "";
        private List<String> stun = DEFAULT_STUN;
        private boolean p2p = true;
        private boolean demo;
        private boolean allowLoopbackWs;

        public Builder scopes(List<String> s) { scopes.clear(); scopes.addAll(s); return this; }
        public Builder ttlMinutes(int m) { ttlSeconds = m * 60; return this; }
        public Builder relayUrl(String u) { relayUrl = u; return this; }
        public Builder relayToken(String t) { relayToken = t; return this; }
        public Builder stun(List<String> s) { stun = s; return this; }
        public Builder p2p(boolean b) { p2p = b; return this; }
        public Builder demo(boolean b) { demo = b; return this; }
        /** Debug builds only: permit ws:// to 127.0.0.1 / 10.0.2.2. */
        public Builder allowLoopbackWs(boolean b) { allowLoopbackWs = b; return this; }

        /** @throws IllegalArgumentException with a user-presentable message */
        public SessionConfig build() {
            if (scopes.isEmpty()) throw new IllegalArgumentException("Add at least one folder.");
            Set<String> seen = new HashSet<>();
            for (String s : scopes) {
                PathValidator.checkScope(s);
                if (!seen.add(s)) throw new IllegalArgumentException("Duplicate folder name: " + s);
            }
            boolean ok = false;
            for (int m : TTL_CHOICES_MINUTES) ok |= ttlSeconds == m * 60;
            if (!ok) throw new IllegalArgumentException("Session length must be 15, 30 or 60 minutes.");
            String err = relayUrlProblem(relayUrl == null ? "" : relayUrl.trim(), allowLoopbackWs);
            if (err != null) throw new IllegalArgumentException(err);
            if (!p2p && (relayUrl == null || relayUrl.trim().isEmpty())) {
                throw new IllegalArgumentException("Enable direct connections or set a relay URL.");
            }
            return new SessionConfig(this);
        }
    }

    /** Returns null if acceptable. Empty = no relay. */
    public static String relayUrlProblem(String url, boolean allowLoopbackWs) {
        if (url.isEmpty()) return null;
        URI u;
        try {
            u = new URI(url);
        } catch (URISyntaxException e) {
            return "Relay URL is not a valid URL.";
        }
        String scheme = u.getScheme() == null ? "" : u.getScheme().toLowerCase(java.util.Locale.ROOT);
        String host = u.getHost();
        if (host == null || host.isEmpty()) return "Relay URL needs a host name.";
        if (u.getUserInfo() != null) return "Relay URL must not contain a user name or password.";
        if (scheme.equals("wss")) return null;
        if (scheme.equals("ws") && allowLoopbackWs
                && (host.equals("127.0.0.1") || host.equals("10.0.2.2") || isPrivateLanIPv4(host))) {
            return null;
        }
        return "Relay URL must start with wss://";
    }

    /** 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16 as a dotted literal (no DNS). */
    static boolean isPrivateLanIPv4(String host) {
        String[] p = host.split("\\.", -1);
        if (p.length != 4) return false;
        int[] o = new int[4];
        for (int i = 0; i < 4; i++) {
            if (p[i].isEmpty() || p[i].length() > 3) return false;
            for (char c : p[i].toCharArray()) if (c < '0' || c > '9') return false;
            o[i] = Integer.parseInt(p[i]);
            if (o[i] > 255) return false;
        }
        return o[0] == 10 || (o[0] == 172 && o[1] >= 16 && o[1] <= 31) || (o[0] == 192 && o[1] == 168);
    }

    public String toJson() {
        StringBuilder sb = new StringBuilder(256).append("{\"scopes\":[");
        for (int i = 0; i < scopes.size(); i++) {
            if (i > 0) sb.append(',');
            Json.quote(sb, scopes.get(i));
        }
        sb.append("],\"ttl_seconds\":").append(ttlSeconds);
        sb.append(",\"relay_url\":");
        Json.quote(sb, relayUrl);
        sb.append(",\"relay_token\":");
        Json.quote(sb, relayToken);
        sb.append(",\"stun\":[");
        for (int i = 0; i < stun.size(); i++) {
            if (i > 0) sb.append(',');
            Json.quote(sb, stun.get(i));
        }
        sb.append("],\"p2p\":").append(p2p);
        if (demo) sb.append(",\"demo\":true");
        if (allowLoopbackWs) sb.append(",\"allow_lan_ws\":true");
        return sb.append('}').toString();
    }
}
