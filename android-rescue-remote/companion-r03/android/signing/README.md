# TEST-ONLY signing key

`test-release.jks` is a **throwaway test key** for the R0.3 prototype. It is not secret.

| | |
|---|---|
| File | `signing/test-release.jks` (PKCS12) |
| Alias | `arr-test` |
| Store and key password | `arr-test-only-not-secret` (public on purpose) |
| Subject | `CN=Android Rescue Companion TEST ONLY, O=R0.3 prototype` |
| Key | RSA 2048, SHA384withRSA, valid 2026-12-24 to 2028-12-23 (730 days) |
| Certificate SHA-256 | `cb1180b89a0b0d1364d6c58d85d6a314128a46f9dae74a0729010a5caf0e5353` |

Because the password is published, anyone can sign an APK that looks like an
"update" signed with this key. Never distribute a build signed with it, and never
upload one to a store. Use a real key kept outside the repository:

```sh
ARR_KEYSTORE=/secure/path/release.jks ARR_KEYSTORE_PASSWORD=... \
ARR_KEY_ALIAS=... ARR_KEY_PASSWORD=... scripts/build-apk.sh
```

Re-create the test key with:

```sh
keytool -genkeypair -keystore signing/test-release.jks -storetype PKCS12 \
  -storepass arr-test-only-not-secret -keypass arr-test-only-not-secret \
  -alias arr-test -keyalg RSA -keysize 2048 -validity 730 \
  -dname "CN=Android Rescue Companion TEST ONLY, O=R0.3 prototype"
```
