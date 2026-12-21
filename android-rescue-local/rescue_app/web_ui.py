"""Bundle the loopback workspace with its local, offline browser assets."""

from pathlib import Path

ASSETS = Path(__file__).with_name("ui")
VENDOR = ASSETS / "vendor"
INDEX_HTML = """<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Android Rescue Local</title>
<link rel="icon" href="data:,">
<style>
""" + (VENDOR / "xterm.css").read_text(encoding="utf-8") + (ASSETS / "workspace.css").read_text(encoding="utf-8") + """
</style>
</head>
<body>
<a id="skip-workspace" class="skip-link" href="#content">Skip to workspace</a>
<div class="workspace">
  <div class="workbench" id="workbench">
    <header class="topbar">
      <div class="brand"><span id="brand-mark" class="brand-mark" aria-hidden="true"></span><strong>Android Rescue</strong></div>
      <div id="connection-status" class="connection-status" role="status"></div>
      <div class="utilities" id="utilities"></div>
    </header>
    <nav aria-label="Basic workspace" id="navigation"></nav>
    <div id="scan-activity" hidden></div>
    <div id="active-copy"></div>
    <main id="content" tabindex="-1"></main>
    <section id="terminal" aria-label="Terminal" hidden></section>
  </div>
</div>
<div id="message" class="workspace-message" role="status" hidden></div>
<dialog id="dialog" aria-labelledby="dialog-title"></dialog>
<script nonce="__RESCUE_NONCE__">
""" + "\n".join((VENDOR / name).read_text(encoding="utf-8") for name in ("xterm.js", "addon-fit.js")) + """
</script>
<script nonce="__RESCUE_NONCE__">
const TOKEN=__RESCUE_TOKEN__;
""" + "\n".join((ASSETS / name).read_text(encoding="utf-8") for name in (
    "workspace.js", "files.js", "catalog.js", "transfers.js", "terminal.js", "outbound.js", "share.js", "tools.js",
)) + """
</script>
</body>
</html>
"""
