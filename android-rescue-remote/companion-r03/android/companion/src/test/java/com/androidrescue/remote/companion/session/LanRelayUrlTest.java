package com.androidrescue.remote.companion.session;

import static org.junit.Assert.assertFalse;
import static org.junit.Assert.assertNotNull;
import static org.junit.Assert.assertNull;
import static org.junit.Assert.assertTrue;

import org.junit.Test;

/** R0.3: debug builds may use a plain ws:// relay on a private LAN for acceptance tests. */
public class LanRelayUrlTest {
    @Test
    public void privateLanWsOnlyWhenAllowed() {
        assertNull(SessionConfig.relayUrlProblem("ws://192.168.1.20:8787", true));
        assertNull(SessionConfig.relayUrlProblem("ws://10.1.2.3:8787", true));
        assertNull(SessionConfig.relayUrlProblem("ws://172.20.0.5:8787", true));
        assertNotNull(SessionConfig.relayUrlProblem("ws://192.168.1.20:8787", false));
        assertNotNull(SessionConfig.relayUrlProblem("ws://172.32.0.5:8787", true));
        assertNotNull(SessionConfig.relayUrlProblem("ws://8.8.8.8:8787", true));
        assertNotNull(SessionConfig.relayUrlProblem("ws://relay.example.com", true));
        assertNull(SessionConfig.relayUrlProblem("wss://relay.example.workers.dev", false));
    }

    @Test
    public void privateLanParser() {
        assertTrue(SessionConfig.isPrivateLanIPv4("192.168.0.1"));
        assertFalse(SessionConfig.isPrivateLanIPv4("192.168.0"));
        assertFalse(SessionConfig.isPrivateLanIPv4("192.168.0.256"));
        assertFalse(SessionConfig.isPrivateLanIPv4("192.168.0.1a"));
    }
}
