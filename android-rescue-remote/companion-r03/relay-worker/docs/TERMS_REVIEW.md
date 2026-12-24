# Cloudflare terms review for relay v0.3

## R0.4 re-check (24 December 2026, 09:24 UTC)

**Conclusion unchanged: deployment stays DISABLED.** Permitted use is not established. Zero-billing behaviour on Workers Free is supported by the official documentation source, but that is not a contractual term.

| What | Result |
|---|---|
| cloudflare.com `/terms/`, `/service-specific-terms-developer-platform/`, `/service-specific-terms-application-services/`, `/terms-update/`, `/website-terms/` | `web_fetch`: HTTP 403. `curl` from the sandbox: no connection (000). The live legal text was again not readable. |
| developers.cloudflare.com pages | HTTP 403 (`web_fetch`) |
| Official docs source `cloudflare/cloudflare-docs`, branch `production`, commit `2991f688b26724c882b1ab07957539b6069e6ae8` (2026-12-24T04:40:06Z), 7 files fetched from raw.githubusercontent.com | **OK.** The statements below are read from these files. |
| `remote_web_search` | Snippets only (not verified against the pages) |

**Verified in the docs source.** Paraphrased, with no quote over 30 words:

- **Workers limits** (`workers/platform/limits.mdx`): Workers Free has a daily limit of 100,000 requests that resets at midnight UTC. Beyond it Cloudflare returns Error 1027 ("fail closed" returns the 1027 page). The page also describes optional spending limits; those concern Workers Paid usage charges.
- **Durable Objects pricing** (`durable-objects/platform/pricing.mdx`):
  - On the Free plan, exceeding any free-tier limit makes further Durable Object operations fail with an error.
  - Exceeding the daily row limits prevents SQLite-backed objects from starting until the reset at 00:00 UTC.
- **Free allowances** (`partials/durable-objects/durable-objects-pricing.mdx`): 13,000 GB-s per day of duration, billed at 128 MB while the object is active and not eligible for hibernation. Incoming WebSocket messages count 20:1 for billing only.
- **Unchanged from R0.3:** the large-files policy page still anchors the restriction under the CDN Free/Pro/Business terms.

**New secondary signals** (search snippets, unverified; ≤ 30 words each):

| Source | Snippet |
|---|---|
| community.cloudflare.com/t/992394 (December 2026, about a personal VPN over Tunnel) | "Using the CDN to provide a VPN/proxy service is expressly prohibited in the Terms of Service." |
| community.cloudflare.com/t/816217 (July 2025, personal media via Tunnel) | "File distribution is not allowed on any plans other than Enterprise." |
| github.com/klzgrad/naiveproxy PR #835 (quoting the agreement) | "(j) use the Services to provide a virtual private network or other similar proxy services." Lead-in: "Unless otherwise expressly permitted in writing by Cloudflare". |

**Assessment.**

- **Zero-billing.** A Free account with no payment method fails requests at the limits and does not bill, according to the official docs. The relay governor covers requests, upgrades and rows at 80 %. It does **not** meter Durable Object duration (`docs/SECURITY_REVIEW_R04.md` SR-14). The platform's own cut-off still applies, so this is an availability gap, not a cost risk.
- **Permitted use.** Not established. If anything the risk has grown: two more secondary sources read the agreement as prohibiting proxy-like use and file distribution outside Enterprise. The opaque, token-gated, two-party relay could fall under "other similar proxy services".
- **Condition to enable: unchanged** (below). Physical acceptance therefore uses a relay on the helper's own Mac, on the local network only (`docs/PHYSICAL_ACCEPTANCE.md`). That needs no Cloudflare account and involves no Cloudflare service.

Snippets are quoted in fragments of at most 30 words or paraphrased for licensing compliance.

## R0.3 review (historical)

Access date: **2026-12-24** (attempts between 01:58Z and 02:16Z). This is an engineering review, not legal advice. Nothing was deployed and no account was created.

## Conclusion

**Deployment stays DISABLED.**

- No official Cloudflare legal text could be read verbatim. All five terms pages returned HTTP 403 again, as they did in R0.2.
- Nothing found **explicitly permits** relaying end-to-end-encrypted file bytes between two paired endpoints through Workers or Durable Objects on the Free plan.
- Two restrictions are reported by secondary sources and are plausibly relevant. Neither is verified against the live text:
  1. the Self-Serve Subscription Agreement's **"virtual private network or other similar proxy services"** restriction;
  2. the CDN **large-files** clause.

The code enforces this: `RELAY_ENABLED="0"` and `check-deploy-disabled.mjs`.

**Condition to enable:** the owner obtains written confirmation from Cloudflare, or a legal review of the live Self-Serve Subscription Agreement, the Developer Platform Service-Specific Terms and the 2027-01-15 updated agreement, stating that this use is permitted. "This use" means a token-gated relay that forwards opaque, end-to-end-encrypted bytes only between an owner-paired phone and desktop, bounded per room and per day. That confirmation must be filed next to this document before anyone flips `RELAY_ENABLED`.

## 1. Access attempts

| URL | Tool | Result |
|---|---|---|
| https://www.cloudflare.com/terms/ | web_fetch | HTTP 403 Forbidden |
| https://www.cloudflare.com/service-specific-terms-developer-platform/ | web_fetch | HTTP 403 |
| https://www.cloudflare.com/service-specific-terms-application-services/ | web_fetch | HTTP 403 |
| https://www.cloudflare.com/website-terms/ | web_fetch | HTTP 403 |
| https://www.cloudflare.com/terms-update/ | web_fetch | HTTP 403. The page exists according to the search index (see §3). |
| https://blog.cloudflare.com/updated-tos/ | web_fetch | HTTP 403 |
| The three cloudflare.com terms URLs | `curl` from the sandbox shell | No connection (status 000) |
| github.com/cloudflare/cloudflare-docs (official docs source, branch `production`, commit `1a32f045780625361212566fe08c07ca1205bb79`, 2026-12-23T22:56:19Z) | `git clone --sparse` | **OK.** This is the source of developers.cloudflare.com. It contains no legal agreements. It does contain policy and limits pages. |
| `remote_web_search` | search index | OK. Snippets only. Not a fetch of the page. |

The Wayback Machine was not used.

## 2. Verified verbatim (official source fetched: cloudflare-docs repo, commit above)

Quotes are exact text from the repository files. The rendered page is the developers.cloudflare.com path shown.

**Large files / video policy.** Page: /fundamentals/reference/policies-compliances/delivering-videos-with-cloudflare/, file `src/content/docs/fundamentals/reference/policies-compliances/delivering-videos-with-cloudflare.mdx`.

> If you are on a Free, Pro, or Business Plan and your application appears to be serving videos or a disproportionate amount of large files without using the appropriate paid service as described below, Cloudflare may redirect your content or take other actions to protect quality of service.

> Cloudflare Tunnel public hostname routes proxy traffic through Cloudflare. On Free, Pro, and Business plans, this traffic is subject to the terms described on this page.

- The page links the underlying terms as `https://www.cloudflare.com/service-specific-terms-application-services/#content-delivery-network-free-pro-or-business`. From the anchor, the large-file restriction sits in a section titled for the **CDN on Free/Pro/Business** in the *Application Services* terms, not the Developer Platform terms. That is an inference from the link anchor; the section text was not read.
- The page does not mention Workers or Durable Objects.

**Free-plan limits.**

- Workers. Page: /workers/platform/limits/, file `src/content/docs/workers/platform/limits.mdx`. The requests row reads `100,000/day`. The text says:
  > Accounts on the Workers Free plan have a daily request limit of 100,000 requests, resetting at midnight UTC. When a Worker exceeds this limit, Cloudflare returns **Error 1027**.
  > Fail closed | Returns a Cloudflare `1027` error page.
- Durable Objects. File `src/content/partials/durable-objects/durable-objects-pricing.mdx`:
  - Requests `100,000 / day`, "Includes HTTP requests, RPC sessions, WebSocket messages, and alarm invocations".
  - Duration `13,000 GB-s / day`.
  - Rows written `100,000 / day`.
  - On the 20:1 ratio: "For compute requests billing-only, a 20:1 ratio is applied to incoming WebSocket messages".
  - Also: "There is no charge for outgoing WebSocket messages, nor for incoming WebSocket protocol pings."
  - And: "Application level auto-response messages handled by `state.setWebSocketAutoResponse()` will not incur additional wall-clock time".
  - RPC example comment: `await durableObjectStub.cat(); // billed as a request`.
- Reset. File `src/content/docs/durable-objects/platform/pricing.mdx`: "Daily free limits reset at 00:00 UTC."

**Rate Limiting binding** (used for the item-4 decision).

- Page /workers/runtime-apis/bindings/rate-limit/:
  - "Rate limits are approximate and apply separately in each Cloudflare location. Requests can exceed your configured limit while counts update in the background."
  - Period: "Must be either `10` or `60`".
  - "If you need one strict limit across all locations, implement a rate limiter with Durable Objects."
- Partial `bindings_per_env.mdx`: Rate Limiting, Local support ✅.
- **Plan availability (Free vs Paid) is not stated** on the binding page.

**WebSocket proxying (technical docs, not terms).** Page /workers/runtime-apis/websockets/:

> This is useful for WebSocket proxying where you need to coordinate the close across both sides of the proxy.

This shows that Cloudflare documents WebSocket proxying as a technical use of the API. It is **not** a statement about what the terms permit.

**Terms location.** Page /workers/platform/claim-deployments/ refers users to "Cloudflare's Terms of Service (https://www.cloudflare.com/terms/)".

## 3. Search-index snippets of official cloudflare.com URLs (NOT verified against the page)

These are snippets returned by the search tool for official URLs. They show that the pages exist and what the index holds. Wording and currency are unverified.

| URL | Snippet (≤ 30 words) |
|---|---|
| cloudflare.com/terms-update/ | Title "Self-Serve Subscription Agreement"; arbitration banner text. Nothing on proxies or large files in the snippet. |
| cloudflare.com/enterpriseterms/ | "An updated version of this agreement goes into effect January 15, 2027." (Enterprise agreement; the Self-Serve date is reported identical by press, see §4.) |
| cloudflare.com/service-specific-terms-developer-platform/ | Only the preamble: the terms "supplement the applicable master agreement(s) located at https://www.cloudflare.com/legal/terms/". No Workers/DO clause in the snippet. |
| cloudflare.com/service-specific-terms-application-services/ | Same preamble only |
| blog.cloudflare.com/updated-tos/ (May 2023) | "our terms had not kept pace with the rapid innovation here at Cloudflare, especially with respect to our Developer Platform." |
| blog.cloudflare.com/terms-and-privacy-policy-update/ | Title "Building for the next era: Updates to Cloudflare's Privacy Policy and Subscription Agreements". The snippet covers only the AI/cybersecurity intro. |
| developers.cloudflare.com/changelog (Workers, 2025-04-07) | "Durable Objects can now be used with zero commitment on the Workers Free plan …" |

## 4. Secondary sources (quotes of the terms by third parties): UNVERIFIED

| Topic | Source | Quoted text (≤ 30 words) |
|---|---|---|
| Proxy/VPN restriction | github.com/klzgrad/naiveproxy PR #835 | "… you will not and you have no right to: (j) use the Services to provide a virtual private network or other similar proxy services." The quoted lead-in is "Unless otherwise expressly permitted in writing by Cloudflare". |
| Proxy/VPN restriction date | community.cloudflare.com/t/748125 (forum reply) | Says the ToS was updated on Dec 3, 2024 to call out that proxy services such as a VPN are prohibited on Cloudflare's network unless explicitly approved (paraphrased). |
| Large-files CDN clause | community.cloudflare.com/t/525829 (2023) | "Cloudflare offers specific Paid Services (e.g., the Developer Platform, Images, and Stream) that you must use in order to serve video and other large files via the CDN." The quote is prefixed by "Unless you are an Enterprise customer". |
| Scope of that clause | community.cloudflare.com/t/517388 (quoting the 2023 blog) | "We want to be clear that this restriction only applies to use of our CDN." |
| Hosted-on-Cloudflare exception | community.cloudflare.com/t/538782 (quoting the 2023 blog) | Large files may be served via the CDN "so long as that content is hosted by a Cloudflare service like Stream, Images, or R2." |
| 2027-01-15 effective date | it-boltwise.de, webpublisherpro.com, daily.dev (press, 2026-12) | Updated Enterprise and Self-Serve agreements and Privacy Policy take effect 2027-01-15 for standard-terms customers. The coverage is about "Network Data", not proxies (paraphrased). |

Search-result content in §3 and §4 is quoted in fragments of at most 30 words, or paraphrased where marked, for licensing compliance.

## 5. Assessment by topic

| Topic | What is verified | What is unverified | Relevance to this relay |
|---|---|---|---|
| Proxy/VPN restriction | Nothing from the live agreement | Clause text (j) and its Dec 2024 date, from secondary sources only | **Main risk.** A route-scoped, token-gated relay between two owner-paired endpoints is not a general-purpose VPN or proxy: no arbitrary destinations, no third-party traffic, and strangers get nothing forwarded. Whether Cloudflare would read "other similar proxy services" to include it is **not known**. The clause reportedly allows written permission, which is the route to enabling. |
| Large-file / non-HTML content | Docs policy page (verbatim, §2). The underlying terms section is anchored under CDN Free/Pro/Business. | Clause text. Whether it applies to Workers or DO WebSocket payloads. | Ambiguous. The secondary quote names "the Developer Platform" as the paid service to use for large files, which suggests Workers-generated traffic is the *permitted* route. It also calls the Developer Platform a "Paid Service", which leaves Workers **Free** unclear. |
| Acceptable use | Nothing fetched. No separate AUP page was reachable. | Everything | Unknown |
| Free plan limits | Verbatim (§2): Workers 100,000/day with Error 1027; DO 100,000 requests/day including WS messages, 13,000 GB-s, 100,000 rows written, reset 00:00 UTC, 20:1 "billing-only" | How enforcement counts WS messages (community reports suggest 1:1) | The governor uses 80 % of these and ratio 1 (RELAY.md) |
| WebSocket relaying | Technical docs mention WebSocket proxying (verbatim, §2) | Any terms statement permitting or forbidding it | None found either way |
| 2027-01-15 update | That the update exists (search snippet of the official page) | Its content regarding proxies, large files and the Developer Platform | **Must be read before any deployment decision.** It takes effect 22 days after this review. |

## 6. What would change this conclusion

- The owner reads the live agreements (a browser from a normal network), records the exact current clauses with section numbers and the 2027-01-15 version, and obtains Cloudflare's written confirmation, or a legal opinion, for this specific use.
- Without that, the relay remains a local-qualification artefact. The helper-operated model, where each helper runs their own account, shifts terms exposure but does not remove it.
