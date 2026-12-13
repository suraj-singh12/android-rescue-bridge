# Bundled terminal dependencies

Android Rescue Local embeds official prebuilt browser distributions from the xterm.js project. Python and the packaged app read them from `rescue_app/ui/vendor/`. The operator needs no Node.js, npm, CDN, internet connection, or external font.

| npm package | Pinned version | Registry tarball integrity (SHA-512 SRI) |
| --- | --- | --- |
| `@xterm/xterm` | 6.0.0 | `sha512-TQwDdQGtwwDt+2cgKDLn0IRaSxYu1tSUjgKarSDkUM0ZNiSRXFpjxEsvc/Zgc5kq5omJ+V0a8/kIM2WD3sMOYg==` |
| `@xterm/addon-fit` | 0.11.0 | `sha512-jYcgT6xtVYhnhgxh3QgYDnnNMYTcf8ElbxxFzX0IZo+vabQqSPAjC3c1wJrKB5E19VwQei89QCiZZP86DCPF7g==` |

The npm metadata for both packages identifies upstream commit `f447274f430fd22513f6adbf9862d19524471c04`. Both are MIT-licensed. The vendored license files retain the package notices. Fit only measures the visible terminal and calculates rows and columns. The browser uses the bundled default DOM renderer.

| Vendored file | SHA-256 |
| --- | --- |
| `xterm.js` | `14903579ff54664cd72f8e8699e6961a6272c21863ec1c3b118cdc8af5d4a972` |
| `xterm.css` | `854a7c0fb70e8b1a083c16797ab827299fb18744f5ad34f227b48337e33293c6` |
| `xterm.LICENSE` | `b569f629d00f2626a8100df2a1798210535621e42164dfd426a6fe5aac7b0ccd` |
| `addon-fit.js` | `ba3ea256ce0620a0992a197d6c9baea64823fc93d8da07a9e366ca9943c18527` |
| `addon-fit.LICENSE` | `e256f01188af527e4d06d21d06fbf785ae9c50d4b328bf03cbe0ba7f0aa4228f` |

To rebuild the bundle offline, seed a trusted cache with the two pinned tarballs from the official npm registry. Verify the SHA-512 values above before reading either archive. For example, run `openssl dgst -sha512 -binary xterm-6.0.0.tgz | openssl base64 -A` and compare the result to the value after `sha512-`. Extract individual archive members with `tar -xOf`. Use `package/lib/xterm.js`, `package/css/xterm.css`, and `package/LICENSE` from the core archive. Use `package/lib/addon-fit.js` and `package/LICENSE` from the fit archive. Rename the license files as listed above and verify the resulting SHA-256 values using `shasum -a 256`. The pinned registry metadata and origin tarballs are available at [@xterm/xterm 6.0.0](https://registry.npmjs.org/@xterm/xterm/6.0.0) and [@xterm/addon-fit 0.11.0](https://registry.npmjs.org/@xterm/addon-fit/0.11.0).

For an update, review release notes and security advisories, choose compatible stable versions, update the pinned checksums and licenses, and run the PTY, browser, and packaging checks. The build script copies the entire `rescue_app` tree into the unsigned macOS bundle, including these assets. [Upstream releases](https://github.com/xtermjs/xterm.js/releases)

Terminal data is untrusted device output. The app intercepts clipboard, hyperlink, title and palette OSC commands. Window operations stay disabled. The workspace uses a nonce-based script policy and permits loopback API calls on the page's own origin. Device strings used in previews are escaped. Review xterm.js security advisories when updating because a parser or browser flaw can affect any application that renders terminal output. [Integration](https://github.com/xtermjs/xterm.js) · [Addons](https://xtermjs.org/docs/guides/using-addons/) · [Flow control](https://xtermjs.org/docs/guides/flowcontrol/) · [Security](https://xtermjs.org/docs/guides/security/)
