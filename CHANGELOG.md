# Changelog

All notable changes to Short links are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/). The version in `filex-app.json`
is the one a tag must match, and a version's section is its GitHub release's
notes - what filex shows an administrator when it offers the update
(`go run ./tools/notes <version>`).

## [Unreleased]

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
