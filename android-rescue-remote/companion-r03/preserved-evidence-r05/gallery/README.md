# R0.5 Android gallery

[Evidence index](../README.md) · [Design decisions](../DESIGN.md) · [Qualification](../QUALIFICATION.md) · [Owner checks](../PHYSICAL_ACCEPTANCE.md)

**95 native Android view renders** from the [Robolectric fixture](../../android/companion/src/test/java/com/androidrescue/remote/companion/ui/GalleryTest.java). The fixture draws the app’s activities with synthetic data at API 36 and mdpi. These are separate views of the states. The system picker, keyboard, notification shade and physical connection are outside the captures. No walkthrough recording was made.

[![Overview of the welcome, review, invitation, approval, transfer and stopped states](overview.jpg)](overview.jpg)

## Browse by configuration

Open a contact sheet for a quick overview. The task tables below link to each original PNG.

| Configuration | Viewport | Text | Theme |
| --- | --- | --- | --- |
| [Light sheet](light.jpg) | 390 × 800 | 100% | Light |
| [Dark sheet](dark.jpg) | 390 × 800 | 100% | Dark |
| [Compact sheet](compact.jpg) | 320 × 568 | 150% | Light |
| [Landscape sheet](landscape.jpg) | 800 × 360 | 100% | Dark |
| [Tablet sheet](tablet.jpg) | 800 × 1024 | 100% | Light |

## Browse by task

On smaller screens the content scrolls above fixed actions. Compare the two approval frames to see when Allow becomes available. The last four outcomes are alternatives.

### Choose folders and configure access

| State | Light | Dark | Compact | Landscape | Tablet |
| --- | --- | --- | --- | --- | --- |
| Welcome | [Light](light/01-welcome.png) | [Dark](dark/01-welcome.png) | [Compact](compact/01-welcome.png) | [Landscape](landscape/01-welcome.png) | [Tablet](tablet/01-welcome.png) |
| Folder review | [Light](light/02-review.png) | [Dark](dark/02-review.png) | [Compact](compact/02-review.png) | [Landscape](landscape/02-review.png) | [Tablet](tablet/02-review.png) |
| Connection settings | [Light](light/03-settings.png) | [Dark](dark/03-settings.png) | [Compact](compact/03-settings.png) | [Landscape](landscape/03-settings.png) | [Tablet](tablet/03-settings.png) |
| Invalid address | [Light](light/04-invalid.png) | [Dark](dark/04-invalid.png) | [Compact](compact/04-invalid.png) | [Landscape](landscape/04-invalid.png) | [Tablet](tablet/04-invalid.png) |
| Ready to start | [Light](light/04-ready.png) | [Dark](dark/04-ready.png) | [Compact](compact/04-ready.png) | [Landscape](landscape/04-ready.png) | [Tablet](tablet/04-ready.png) |
| Notification permission denied | [Light](light/05-permission.png) | [Dark](dark/05-permission.png) | [Compact](compact/05-permission.png) | [Landscape](landscape/05-permission.png) | [Tablet](tablet/05-permission.png) |

### Invite and approve

| State | Light | Dark | Compact | Landscape | Tablet |
| --- | --- | --- | --- | --- | --- |
| Creating an invite | [Light](light/06-starting.png) | [Dark](dark/06-starting.png) | [Compact](compact/06-starting.png) | [Landscape](landscape/06-starting.png) | [Tablet](tablet/06-starting.png) |
| Waiting for the helper | [Light](light/07-invite.png) | [Dark](dark/07-invite.png) | [Compact](compact/07-invite.png) | [Landscape](landscape/07-invite.png) | [Tablet](tablet/07-invite.png) |
| Compare codes | [Light](light/08-compare.png) | [Dark](dark/08-compare.png) | [Compact](compact/08-compare.png) | [Landscape](landscape/08-compare.png) | [Tablet](tablet/08-compare.png) |
| Confirmed match | [Light](light/09-confirm.png) | [Dark](dark/09-confirm.png) | [Compact](compact/09-confirm.png) | [Landscape](landscape/09-confirm.png) | [Tablet](tablet/09-confirm.png) |

### Share and reconnect

| State | Light | Dark | Compact | Landscape | Tablet |
| --- | --- | --- | --- | --- | --- |
| Direct connection | [Light](light/10-connected.png) | [Dark](dark/10-connected.png) | [Compact](compact/10-connected.png) | [Landscape](landscape/10-connected.png) | [Tablet](tablet/10-connected.png) |
| Transfer activity | [Light](light/11-transfer.png) | [Dark](dark/11-transfer.png) | [Compact](compact/11-transfer.png) | [Landscape](landscape/11-transfer.png) | [Tablet](tablet/11-transfer.png) |
| Network interruption | [Light](light/12-offline.png) | [Dark](dark/12-offline.png) | [Compact](compact/12-offline.png) | [Landscape](landscape/12-offline.png) | [Tablet](tablet/12-offline.png) |
| Ready to reconnect | [Light](light/13-reconnect.png) | [Dark](dark/13-reconnect.png) | [Compact](compact/13-reconnect.png) | [Landscape](landscape/13-reconnect.png) | [Tablet](tablet/13-reconnect.png) |
| Relay connection | [Light](light/14-relay.png) | [Dark](dark/14-relay.png) | [Compact](compact/14-relay.png) | [Landscape](landscape/14-relay.png) | [Tablet](tablet/14-relay.png) |

### End a session

| State | Light | Dark | Compact | Landscape | Tablet |
| --- | --- | --- | --- | --- | --- |
| Expired | [Light](light/15-expired.png) | [Dark](dark/15-expired.png) | [Compact](compact/15-expired.png) | [Landscape](landscape/15-expired.png) | [Tablet](tablet/15-expired.png) |
| Stopped by owner | [Light](light/16-revoked.png) | [Dark](dark/16-revoked.png) | [Compact](compact/16-revoked.png) | [Landscape](landscape/16-revoked.png) | [Tablet](tablet/16-revoked.png) |
| Request denied | [Light](light/17-denied.png) | [Dark](dark/17-denied.png) | [Compact](compact/17-denied.png) | [Landscape](landscape/17-denied.png) | [Tablet](tablet/17-denied.png) |
| Session error | [Light](light/18-error.png) | [Dark](dark/18-error.png) | [Compact](compact/18-error.png) | [Landscape](landscape/18-error.png) | [Tablet](tablet/18-error.png) |
