# 11. Sources

Part of the [feasibility package](README.md). Every external page used, with the date read (all 2026-12-23) and how it was read. "Fetched" means the page text was retrieved and the relevant part read. "Snippet" means only a search-result excerpt was seen, so the claim should be re-checked at the source before it is relied on. Short paraphrases only; no long quotations.

## Android platform

| Topic | URL | How read | Used for |
| --- | --- | --- | --- |
| ADB over Wi-Fi design | <https://android.googlesource.com/platform/packages/modules/adb/+/refs/heads/main/docs/dev/adb_wifi.md> | Fetched | Legacy `adb tcpip` is unencrypted and open to eavesdropping and man-in-the-middle. Wireless debugging uses TLS and a random port, with pairing by code or QR. |
| ADB tool overview | <https://developer.android.com/tools/adb> | Fetched, partial | `adb tcpip 5555` flow needs USB first; wireless debugging prerequisites. |
| Foreground service types | <https://developer.android.com/develop/background-work/services/fgs/service-types> | Fetched, `connectedDevice` section | Meaning and prerequisites of `connectedDevice`; suggestion of the companion device manager as an alternative. |
| Foreground service timeouts | <https://developer.android.com/develop/background-work/services/fgs/timeout> | Fetched | 6 hours per 24 hours applies to `dataSync` and `mediaProcessing` only (and a stricter limit for `shortService`). |
| User-initiated data transfer jobs | <https://developer.android.com/develop/background-work/background-tasks/uidt> | Fetched, first part | Android 14 UIDT jobs for user-started transfers. |
| User stops an app with a foreground service | <https://developer.android.com/develop/background-work/services/fgs/handle-user-stopping> | Snippet | Android 13 Task Manager lets users stop such apps. |
| All files access | <https://developer.android.com/training/data-storage/manage-all-files> | Fetched | What `MANAGE_EXTERNAL_STORAGE` grants and excludes; Google Play restriction; permitted use cases. |
| Storage Access Framework restrictions | <https://developer.android.com/training/data-storage/shared/documents-files> | Fetched, partial | Tree picker cannot grant storage root, `Download`, `Android/data` or `Android/obb` on Android 11 and later. |
| Selected photos access | <https://developer.android.com/about/versions/14/changes/partial-photo-video-access> | Fetched | Android 14 partial media access and temporary URI access. |
| Hardware serial restrictions | <https://developer.android.com/reference/android/os/Build> (`getSerial`) | Fetched, partial | Normal apps cannot read the serial on API 29 and later. |
| TLS defaults by API level | <https://developer.android.com/reference/javax/net/ssl/SSLSocket> | Fetched, partial | TLS 1.3 supported and enabled from API 29. |

## Networking background

| Topic | URL | How read | Used for |
| --- | --- | --- | --- |
| NAT traversal, CGNAT, hairpinning | <https://tailscale.com/blog/how-nat-traversal-works> | Fetched, selected sections | CGNAT adds a NAT layer; hairpin support varies; relaying is the last resort. |
| Tailscale connection types | <https://tailscale.com/kb/1257/connection-types> | Fetched, selected sections | Direct, DERP and peer relay paths; DERP described as limited quality of service. |
| Tailscale plans | <https://tailscale.com/kb/1251/pricing-faq/> and <https://tailscale.com/pricing> | Snippet | Personal plan: 3 users, 100 devices, not for business use. |

Background standards not read in this session and cited only by subject, not as evidence: ICE (RFC 8445), STUN (RFC 8489), TURN (RFC 8656), carrier-grade NAT requirements (RFC 6888), QUIC (RFC 9000), TLS 1.3 (RFC 8446).

## Provider terms and prices

| Topic | URL | How read | Used for |
| --- | --- | --- | --- |
| Cloudflare terms change | <https://blog.cloudflare.com/updated-tos/> | Fetched | Section 2.8 content restriction moved to CDN-specific terms and the HTML versus non-HTML test removed. Large files hosted outside Cloudflare remain restricted on its CDN. |
| Cloudflare Developer Platform terms | <https://www.cloudflare.com/service-specific-terms-developer-platform/> | Fetched | Cloudflare may limit requests that put an undue burden on its network. No explicit large-transfer clause found for relay use. |
| Cloudflare Tunnel public hostname note | <https://developers.cloudflare.com/tunnel/concepts/routing/> | Fetched | On Free, Pro and Business plans, serving video and large files through public hostname routes needs a specific paid service. |
| Cloudflare Realtime and TURN pricing | <https://developers.cloudflare.com/realtime/sfu/pricing/> | Fetched | USD 0.05 per GB, first 1,000 GB per month free, shared by SFU and TURN. |
| Cloudflare Durable Objects pricing | <https://developers.cloudflare.com/durable-objects/platform/pricing> | Fetched | Free plan: 100,000 requests per day, 20:1 WebSocket message ratio, 13,000 GB-s per day, 128 MB billed memory. |
| Cloudflare Durable Objects limits | <https://developers.cloudflare.com/durable-objects/platform/limits/> | Snippet | 32 MiB maximum received WebSocket message. |
| Hetzner Cloud cost-optimized plans | <https://www.hetzner.com/cloud/cost-optimized/> | Fetched | CX23 at EUR 5.99, CAX11 at EUR 6.49 excluding VAT, 20 TB included traffic in the EU. Shown as "not available" when read. |
| Hetzner 2026 price changes | <https://www.bitdoze.com/hetzner-cloud-cost-optimized-plans/> and <https://betterstack.com/community/guides/web-servers/hetzner-cloud-review/> | Snippet | Prices rose on 1 April and 15 June 2026. Secondary sources. |
| Oracle Always Free | <https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm> | **Fetch returned no usable text**; figures from secondary snippets (<https://dev.to/epifive/oracle-cloud-always-free-what-you-get-2026-and-how-to-sign-up-13gg>, <https://dev.to/karthik_yk/oracles-famous-free-4-core24gb-arm-tier-is-now-2-core12gb-check-the-docs-2jln>) | 10 TB outbound per month, 2 OCPU and 12 GB Ampere, idle reclaim. Verify at oracle.com. |
| ngrok free plan | <https://ngrok.com/docs/pricing-limits/free-plan-limits> and error pages <https://ngrok.com/docs/errors/err_ngrok_725>, <https://ngrok.com/docs/errors/err_ngrok_729> | Snippet | 1 GB data per month, 20,000 requests, 5,000 TCP connections per month. |

## Repository and GitHub state

| Item | Source | Read |
| --- | --- | --- |
| Open pull requests: none | <https://api.github.com/repos/suraj-singh12/android-rescue-bridge/pulls?state=open> | Fetched |
| Releases v3.1.0 and v3.0.0 | <https://api.github.com/repos/suraj-singh12/android-rescue-bridge/releases> | Fetched |
| `main` 29bd1317, tag `v3.1.0` ab2d211, `dev` 7209f44 | `git ls-remote origin` | Run locally |
