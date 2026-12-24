package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertEquals;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.fail;

import java.util.Arrays;
import java.util.Collections;

import org.junit.Test;

public class SessionConfigTest {
    @Test
    public void defaultJsonMatchesContract() {
        SessionConfig c = new SessionConfig.Builder().scopes(Arrays.asList("DCIM", "Documents")).build();
        assertEquals("{\"scopes\":[\"DCIM\",\"Documents\"],\"ttl_seconds\":1800,\"relay_url\":\"\",\"relay_token\":\"\","
                + "\"stun\":[\"stun:stun.cloudflare.com:3478\"],\"p2p\":true}", c.toJson());
    }

    @Test
    public void relayAndDemo() {
        SessionConfig c = new SessionConfig.Builder().scopes(Collections.singletonList("A"))
                .ttlMinutes(15).relayUrl(" wss://relay.example.workers.dev ").relayToken("t\"k").demo(true).build();
        assertEquals("{\"scopes\":[\"A\"],\"ttl_seconds\":900,\"relay_url\":\"wss://relay.example.workers.dev\","
                + "\"relay_token\":\"t\\\"k\",\"stun\":[\"stun:stun.cloudflare.com:3478\"],\"p2p\":true,\"demo\":true}", c.toJson());
    }

    @Test
    public void tokenDroppedWithoutRelay() {
        SessionConfig c = new SessionConfig.Builder().scopes(Collections.singletonList("A")).relayToken("secret").build();
        assertEquals("", c.relayToken);
    }

    @Test
    public void ttlChoicesOnly() {
        for (int m : new int[]{15, 30, 60}) {
            assertEquals(m * 60, new SessionConfig.Builder().scopes(Collections.singletonList("A")).ttlMinutes(m).build().ttlSeconds);
        }
        for (int m : new int[]{0, 1, 45, 61, 600}) {
            try {
                new SessionConfig.Builder().scopes(Collections.singletonList("A")).ttlMinutes(m).build();
                fail("ttl " + m);
            } catch (IllegalArgumentException expected) {
            }
        }
    }

    @Test
    public void rejectsBadScopes() {
        for (java.util.List<String> s : Arrays.asList(Collections.<String>emptyList(), Arrays.asList("a", "a"),
                Collections.singletonList(".."), Collections.singletonList("a/b"))) {
            try {
                new SessionConfig.Builder().scopes(s).build();
                fail(s.toString());
            } catch (IllegalArgumentException expected) {
            }
        }
    }

    @Test
    public void relayUrlPolicy() {
        assertNull(SessionConfig.relayUrlProblem("", false));
        assertNull(SessionConfig.relayUrlProblem("wss://relay.example.workers.dev/path", false));
        assertNull(SessionConfig.relayUrlProblem("WSS://relay.example.workers.dev", false));
        assertNull(SessionConfig.relayUrlProblem("ws://127.0.0.1:8787", true));
        assertNull(SessionConfig.relayUrlProblem("ws://10.0.2.2:8787/ws", true));
        String[] bad = {"ws://127.0.0.1:8787", "ws://relay.example.dev", "http://x", "https://x", "wss://",
                "wss://user:pw@relay.example.dev", "relay.example.dev", "ws://127.0.0.2", "javascript:alert(1)", "wss://a b"};
        for (String u : bad) {
            if (SessionConfig.relayUrlProblem(u, false) == null) fail("accepted " + u);
        }
        // R0.3: debug builds (allowLoopbackWs) accept private-LAN ws:// for physical acceptance; release never.
        if (SessionConfig.relayUrlProblem("ws://192.168.1.5:8787", false) == null) fail("LAN ws accepted without debug allowance");
        if (SessionConfig.relayUrlProblem("ws://192.168.1.5:8787", true) != null) fail("LAN ws refused in debug");
    }
}
