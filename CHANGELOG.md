# Changelog

All notable changes to Short links are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/). The version in `filex-app.json`
is the one a tag must match, and a version's section is its GitHub release's
notes - what filex shows an administrator when it offers the update
(`go run ./tools/notes <version>`).

## [Unreleased]

## [0.2.0] - 2026-12-05

It still installs on filex 0.60.0 and later. The code field in Get short
link needs filex 0.64.0; on an older filex everything else in this version
works.

### Added

- **A code of your own in Get short link**
  ([#1](https://github.com/BRF-Tech/filex-shortlink/issues/1), requested by
  @jjaard). A person holding *Choose a code by hand* types it in the share
  dialog, on a file request or in My shares (`l.example.com/offer`); left
  empty, the code is drawn as before. *Shorten any address* is not needed
  for it. A taken code, or one against the rule, is refused in the person's
  language under the field. Needs filex 0.64.0; on an older filex Get short
  link works as before, without the field.

### Changed

- **Codes by hand, addresses outside filex and the lifetime of a new link are
  settings now** (Admin → Plugins → Apps → Short links → Settings): they
  change at any time, without Reconfigure and without losing a link. The
  wizard asks only the code rule (alphabet, case, length), which still needs
  Reconfigure to change. A changed lifetime applies to links made from then
  on; a link keeps the end it was made with. An upgrade from 0.1.0 changes
  nothing by itself: a setting left unanswered keeps what the 0.1.0 wizard
  said.
- The README no longer says the short address is "of your choosing": the
  administrator sets the domain and path, the code is drawn at random, and it
  says where and with which permission a code of your own is typed.
- **Built against filex 0.64.0's guest SDK, with Go 1.26.** `go.mod` pins
  `github.com/brf-tech/filex/backend v0.64.0` and the toolchain
  `go1.26.11`; building from source needs Go 1.26 or newer (Go downloads the
  pinned toolchain itself).

## [0.1.0] - 2026-11-12

The first version. It needs filex 0.60.0 or later: public routes, the setup
wizard, the link-shortener role and an app's own data came with it.

### Added

- **Get short link** on a share, a file request and an upload's link (filex
  draws the button; the app makes the address). One filex link has one short
  address: asked again, the app answers the same one, and the address stops
  answering when the filex link ends.
- **A setup wizard**, decided once by an administrator: the alphabet
  (letters and digits, the URL-safe marks too, digits only, emoji, or a set
  of your own), whether case matters, the length, a guessing estimate with a
  45-bit floor that cannot be saved under, codes chosen by hand, addresses
  outside filex, and the default lifetime. The rule holds until the app is
  set up again, which erases every link.
- **Codes drawn at random** (crypto/rand, every symbol equally likely), in
  one canonical form however a code is typed or pasted: percent-encoding,
  NFC, emoji variation selectors and, when case does not matter, case
  folding.
- **The Short links page**: your links with their click counts (switch one
  off, delete it), shortening an address outside filex for people holding
  *Shorten any address*, a code of one's own for people holding *Choose a
  code by hand*, and every link of the tenant for people holding *Manage
  every short link* (administrators by default).
- **Visits:** a live code sends the visitor on; the code followed by `+`
  shows where it goes instead; every code that leads nowhere is the same
  miss, which filex draws as one page and counts against the visitor. A
  click is counted only when filex says a person opened the address (not a
  chat's preview, not a prefetch).
