package com.androidrescue.remote.companion.session;

import android.content.Context;
import android.content.Intent;
import android.content.UriPermission;
import android.net.Uri;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.List;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;
import org.json.JSONArray;
import org.json.JSONObject;

/** Single personal computer, debug evaluation only. Assisted sessions never call save. */
public final class PersonalStore {
    private static final String ALIAS = "arr.r06.personal";
    private static final String PROVIDER = "AndroidKeyStore";
    private static final String CIPHER = "AES/GCM/NoPadding";
    private static final int READ = Intent.FLAG_GRANT_READ_URI_PERMISSION;
    private final Context context;

    public PersonalStore(Context context) { this.context = context; }

    private android.content.SharedPreferences prefs() {
        return context.getSharedPreferences(ALIAS, Context.MODE_PRIVATE);
    }

    public boolean exists() { return prefs().contains("record"); }

    private static KeyStore store() throws Exception {
        KeyStore keys = KeyStore.getInstance(PROVIDER);
        keys.load(null);
        return keys;
    }

    private static String encode(byte[] b) { return Base64.encodeToString(b, Base64.NO_WRAP); }

    static JSONObject create() throws Exception {
        SecureRandom rng = new SecureRandom();
        byte[] key = new byte[32], secret = new byte[16];
        rng.nextBytes(key);
        rng.nextBytes(secret);
        return new JSONObject().put("seed", encode(key)).put("secret", encode(secret));
    }

    public static final class Record {
        final JSONObject window;
        public final String address;
        public final ArrayList<String> names = new ArrayList<>();
        public final ArrayList<Uri> trees = new ArrayList<>();
        /** R0.7: folders whose persisted read grant still exists (subset of names, same order). */
        public final ArrayList<String> available = new ArrayList<>();
        public final ArrayList<Uri> availableTrees = new ArrayList<>();
        public final String fingerprint;

        /** True when the pairing rendezvous is an R0.7 mailbox instead of a local listener. */
        public boolean mailbox() { return address.startsWith("mbox:"); }

        /** Mailbox servers for an R0.7 pairing; empty for R0.6 local pairings. */
        public ArrayList<String> servers() {
            ArrayList<String> out = new ArrayList<>();
            if (mailbox()) out.add(address.substring(5));
            return out;
        }

        Record(JSONObject obj) throws Exception {
            window = obj.getJSONObject("window");
            byte[] pin = Base64.decode(window.getString("pin"), Base64.DEFAULT);
            if (pin.length != 32) throw new SecurityException();
            StringBuilder label = new StringBuilder();
            for (int i = 0; i < 6; i++) label.append(String.format(java.util.Locale.ROOT, "%02X", pin[i]));
            fingerprint = label.toString();
            address = obj.getString("address");
            JSONArray folders = obj.getJSONArray("trees");
            for (int i = 0; i < folders.length(); i++) {
                trees.add(Uri.parse(folders.getString(i)));
                names.add(obj.getJSONArray("names").getString(i));
            }
        }
    }

    private Record decrypt() throws Exception {
        byte[] data = Base64.decode(prefs().getString("record", ""), Base64.DEFAULT);
        Cipher c = Cipher.getInstance(CIPHER);
        c.init(Cipher.DECRYPT_MODE, store().getKey(ALIAS, null), new GCMParameterSpec(128, data, 0, 12));
        Record r = new Record(new JSONObject(new String(c.doFinal(data, 12, data.length - 12), StandardCharsets.UTF_8)));
        List<UriPermission> grants = context.getContentResolver().getPersistedUriPermissions();
        for (int i = 0; i < r.trees.size(); i++) {
            Uri uri = r.trees.get(i);
            if (grants.stream().anyMatch(g -> g.isReadPermission() && uri.equals(g.getUri()))) {
                r.available.add(r.names.get(i));
                r.availableTrees.add(uri);
            }
        }
        return r;
    }

    /** The full record; every authorised folder must still be readable (R0.6 windows). */
    public Record read() throws Exception {
        Record r = decrypt();
        if (r.available.size() != r.names.size()) throw new SecurityException("Folder permission has ended");
        return r;
    }

    /**
     * R0.7 check-ins: the record with only the folders whose grants remain.
     * Never adds folders; a revoked folder simply drops out of scope.
     */
    public Record readAvailable() throws Exception { return decrypt(); }

    void save(JSONObject window, String key, String address, List<String> names, List<Uri> trees) throws Exception {
        if (exists() || !key.matches("[0-9a-f]{64}")) throw new SecurityException();
        byte[] pin = new byte[32];
        for (int i = 0; i < pin.length; i++) pin[i] = (byte) Integer.parseInt(key.substring(2*i, 2*i+2),16);
        JSONObject data = new JSONObject().put("window", window.put("pin", encode(pin)))
                .put("address", address).put("names", new JSONArray(names));
        JSONArray uris = new JSONArray();
        try {
            for (Uri uri : trees) {
                context.getContentResolver().takePersistableUriPermission(uri, READ);
                uris.put(uri.toString());
            }
            data.put("trees", uris);
            KeyGenerator kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, PROVIDER);
            kg.init(new KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setKeySize(256)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
            SecretKey secret = kg.generateKey();
            Cipher c = Cipher.getInstance(CIPHER);
            c.init(Cipher.ENCRYPT_MODE, secret);
            byte[] encrypted = c.doFinal(data.toString().getBytes(StandardCharsets.UTF_8));
            byte[] blob = ByteBuffer.allocate(12 + encrypted.length).put(c.getIV()).put(encrypted).array();
            if (!prefs().edit().putString("record", encode(blob)).commit()) throw new SecurityException();
            read();
        } catch (Exception problem) {
            remove();
            throw problem;
        }
    }

    public boolean remove() {
        boolean ok = prefs().edit().clear().commit();
        try { store().deleteEntry(ALIAS); } catch (Exception e) { ok = false; }
        // Removing the pairing ends every persisted grant in Companion: the
        // recovery folders (read) and the R0.10 file-management folders
        // (read and write), which only work with a pairing anyway.
        for (UriPermission grant : new ArrayList<>(context.getContentResolver().getPersistedUriPermissions())) {
            int modes = (grant.isReadPermission() ? READ : 0)
                    | (grant.isWritePermission() ? Intent.FLAG_GRANT_WRITE_URI_PERMISSION : 0);
            try { context.getContentResolver().releasePersistableUriPermission(grant.getUri(), modes); }
            catch (SecurityException e) { ok = false; }
        }
        return ok;
    }

    void connected() {
        prefs().edit().putLong("last", System.currentTimeMillis())
                .putInt("connections", connections() + 1).apply();
    }

    public int connections() { return prefs().getInt("connections", 0); }
    public long last() { return prefs().getLong("last", 0); }
}
