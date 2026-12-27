package com.androidrescue.remote.companion.session;

import android.security.keystore.KeyGenParameterSpec;

import java.io.InputStream;
import java.io.OutputStream;
import java.security.Key;
import java.security.KeyStoreSpi;
import java.security.Provider;
import java.security.SecureRandom;
import java.security.Security;
import java.security.cert.Certificate;
import java.security.spec.AlgorithmParameterSpec;
import java.util.Collections;
import java.util.Date;
import java.util.Enumeration;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import javax.crypto.KeyGeneratorSpi;
import javax.crypto.SecretKey;
import javax.crypto.spec.SecretKeySpec;

/**
 * Test-only stand-in for the "AndroidKeyStore" provider, which Robolectric
 * does not implement. Keys live in memory; AES-GCM itself is the JVM's.
 * This simulates the store's API, not its hardware protection.
 */
public final class FakeAndroidKeyStore {
    static final Map<String, SecretKey> KEYS = new ConcurrentHashMap<>();

    private FakeAndroidKeyStore() {}

    public static void install() {
        KEYS.clear();
        // Each Robolectric sandbox has its own class loader: replace the provider.
        Security.removeProvider("AndroidKeyStore");
        Security.addProvider(new P());
    }

    static final class P extends Provider {
        @SuppressWarnings("deprecation")
        P() {
            super("AndroidKeyStore", 1.0, "test-only in-memory key store");
            put("KeyStore.AndroidKeyStore", Store.class.getName());
            put("KeyGenerator.AES", Gen.class.getName());
        }
    }

    public static final class Gen extends KeyGeneratorSpi {
        private String alias;

        @Override protected void engineInit(SecureRandom random) { throw new IllegalStateException("spec required"); }

        @Override protected void engineInit(AlgorithmParameterSpec params, SecureRandom random) {
            alias = ((KeyGenParameterSpec) params).getKeystoreAlias();
        }

        @Override protected void engineInit(int keysize, SecureRandom random) { throw new IllegalStateException("spec required"); }

        @Override protected SecretKey engineGenerateKey() {
            byte[] k = new byte[32];
            new SecureRandom().nextBytes(k);
            SecretKey key = new SecretKeySpec(k, "AES");
            KEYS.put(alias, key);
            return key;
        }
    }

    public static final class Store extends KeyStoreSpi {
        @Override public Key engineGetKey(String alias, char[] password) { return KEYS.get(alias); }
        @Override public Certificate[] engineGetCertificateChain(String alias) { return null; }
        @Override public Certificate engineGetCertificate(String alias) { return null; }
        @Override public Date engineGetCreationDate(String alias) { return new Date(); }
        @Override public void engineSetKeyEntry(String a, Key k, char[] p, Certificate[] c) { KEYS.put(a, (SecretKey) k); }
        @Override public void engineSetKeyEntry(String a, byte[] k, Certificate[] c) { throw new UnsupportedOperationException(); }
        @Override public void engineSetCertificateEntry(String a, Certificate c) { throw new UnsupportedOperationException(); }
        @Override public void engineDeleteEntry(String alias) { KEYS.remove(alias); }
        @Override public Enumeration<String> engineAliases() { return Collections.enumeration(KEYS.keySet()); }
        @Override public boolean engineContainsAlias(String alias) { return KEYS.containsKey(alias); }
        @Override public int engineSize() { return KEYS.size(); }
        @Override public boolean engineIsKeyEntry(String alias) { return KEYS.containsKey(alias); }
        @Override public boolean engineIsCertificateEntry(String alias) { return false; }
        @Override public String engineGetCertificateAlias(Certificate cert) { return null; }
        @Override public void engineStore(OutputStream stream, char[] password) { }
        @Override public void engineLoad(InputStream stream, char[] password) { }
    }
}
