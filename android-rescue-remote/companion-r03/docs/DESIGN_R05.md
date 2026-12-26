# Companion design and maintenance

## The owner’s decision

Use one question at a time. The first action opens Android’s folder picker. Review shows exactly what may be copied and for how long. The phone needs a signaling address even for direct ICE, so an unconfigured review leads to Connection settings. Saving returns to review and never starts sharing. An alternative persistent dashboard mixed consent, routing and file activity on one surface. That made it harder to tell who had access and to find Stop. A first-run tour repeated information already visible in review.

The invitation itself is private. Send it through Android’s Sharesheet or copy it. The raw text is absent from the UI, notification and activity history. On Android 13 and above the clipboard entry is marked sensitive. Copy still places the invitation on the system clipboard. No helper gains access by receiving it. Compare the independently displayed codes over a trusted channel. The computer name is supplied by the other party. A new request or recreation resets confirmation. Deny is available before confirmation. Back leaves the request undecided and the owner can reopen it.

A continuing foreground notification gives the owner a timer and Stop. The notification omits folder names and the verification code. The app reports observed progress using bytes served and latest file. These can include retries. The phone has no total workload or desktop verification result, so there is no percentage or claim of successful recovery. An approved computer can reconnect until Stop or expiry. A waiting event may also mean a parallel lane closed. Only loss of the default network gets an interruption message. The helper may already have copies when access ends.

## Visual system

Use the Local shield and arrow (repository `docs/images/rescue.svg`), deep green action colour and plain-language review pattern. Prefer native text and inline line icons to illustrations. The launch mark remains green across themes. The canvas, ink, muted labels, selected surface, alert, brand and inverse colours are paired in `values` and `values-night`. Add semantic tokens in both. Use danger for stopping or denying access and inline errors. Labels carry meaning independently of colour.

Framework sans-serif at 14sp for context, 16sp for body and controls, 26sp for page titles and 46sp for code comparison. Controls have 48dp minimum targets and primary actions use 56dp. ReadingColumn caps the layout at 560dp. Content scrolls independently above bottom actions. System bars, cutouts and keyboard insets apply once at the root. Never put Stop inside the scroller. Page changes use a 150ms fade when animators are enabled. Byte updates leave scroll position and countdown intact. Use native buttons and checked state for TalkBack.

## Code map

* MainActivity owns temporary folder selection, timer choice and address. Its saved state is for recreation. The process marker prevents restoring stale folder selections across a process death. No persistable SAF grant is taken. The debug private-LAN URL exception continues through SessionConfig. The Go mobile module ignores demo and relay_token, so neither is presented as a working control.
* SessionModel belongs to the foreground service. SessionStatus maps observed events to shared title, detail and icon resources for both notification and screen. Keep authorization decisions in the existing service and core. The network callback only adds display state to existing debounce behavior.
* ApprovalActivity owns comparison. Retain obscured-touch filtering on both confirmation and Allow. Never derive confirmation from a restored checkmark. Never clear a pending request because of an unrelated waiting event.
* GalleryTest draws these same Android views to bitmaps in Robolectric native graphics mode with synthetic state. From android/ with the real AAR built, run `./gradlew :companion:testDebugUnitTest --tests '*GalleryTest' --rerun-tasks`. Inspect `companion/build/gallery/`. These are viewport captures at mdpi. System UI, actual keyboards, picker, notification shade and device-specific fonts need separate device checks.

## Reference points

Local’s review and verification screenshots, its shield source and the R0.4 acceptance sequence informed the design. Established patterns include contextual onboarding, explicit receiving consent like Quick Share and AirDrop, and Android’s native sharing and touch targets. The Android Material [buttons](https://github.com/material-components/material-components-android/blob/master/docs/components/Button.md) and [progress](https://github.com/material-components/material-components-android/blob/master/docs/components/ProgressIndicator.md) references were available through GitHub. Live Apple and Google guidance sites were inaccessible from the build host. For follow-up review see [Apple onboarding](https://developer.apple.com/design/human-interface-guidelines/onboarding), [Android accessibility](https://developer.android.com/guide/topics/ui/accessibility/apps), [Quick Share](https://support.google.com/android/answer/9286773) and [AirDrop](https://support.apple.com/en-us/119857).
