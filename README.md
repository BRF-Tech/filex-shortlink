# Short links

A [filex](https://github.com/BRF-Tech/filex) app that gives filex links a
short address - `l.example.com/aB3x9kQ2z` instead of a share's long one - on
a domain and path the administrator sets, and counts the clicks. The code is
drawn at random by the rule set at setup; a person you allow may type a code
of their own instead (`l.example.com/offer`). With your permission it
shortens any web address too.

- **Get short link** sits beside filex's own link in the share dialog, on a
  file request (the upload link) and on an upload's answer. Press it before
  you send the link: the short address becomes the one you copy, and a mail
  filex sends for that link carries the short address.
- The **address** is yours to set at setup: a path on filex's own address
  (`files.example.com/l/<code>`), a host of its own (`l.example.com/<code>`),
  or a host and a path (`go.example.com/x/<code>`).
- The **codes** follow a rule you decide once: the alphabet, whether case
  matters, the length. The setup shows how hard a code is to guess and will
  not save a rule under 45 bits.
- **A code of your own** - `l.example.com/offer` - is for people holding
  *Choose a code by hand*, once the **Codes by hand** setting allows it
  ([Settings](#settings)). They type it in **Get short link**: a field *Your
  own code (optional)* sits under the link in the share dialog, on a file
  request and in **My shares** (filex 0.64.0 or later), and in **Shorten an
  address** on the Short links page. Left empty, the app draws the code as
  usual. *Shorten any address* is not needed for it: that one is only for
  addresses outside filex.

![The Short links page: five short links on l.example.com, two of them with a code of their own, where each goes and its clicks](docs/screenshots/short-links.png)

![The share dialog of Proposal 2026.pdf with filex 0.64.0: Get short link beside the link, and under it the field Your own code (optional) with proposal-2026 typed in](docs/screenshots/own-code.png)

## Install

The app needs **filex 0.60.0 or later**, with apps switched on
(`FILEX_APP_PLUGINS_DISABLED` unset). The code field in **Get short link**
needs **filex 0.64.0**; an older filex offers Get short link without it, and
everything else works the same.

- **From GitHub:** Admin → Plugins → Apps → **Install an app** → GitHub
  repository: `BRF-Tech/filex-shortlink`, **Ref:** the release's tag
  (`v0.2.0` is the latest). filex
  reads `filex-app.json` at that tag, downloads `plugin.wasm` from the
  release and refuses it unless it hashes to what the manifest pins.
- **From files:** Admin → Plugins → Apps → Install an app → **Upload
  files**: `plugin.wasm` and `filex-app.json` from the same release (or from
  your own build, `dist/`).

The permission review lists three permissions: **its own data** (the setup
and the links, kept beside filex, never in filex's own database, erased with
the app), **public routes** (answering the short addresses at the address you
give it) and **the link-shortener role** (being handed the filex link a
person asks to shorten, and asking whether it is still open). It reads and
writes no file, sends no mail and has no network access.

![The app's page in filex's admin panel: running, its hash and the three permissions it was granted](docs/screenshots/app-page.png)

## Setting it up

Right after install the app is in its **setup**: it runs nothing until an
administrator has gone through the wizard.

1. **Alphabet** - letters and digits; letters, digits and `- . _ ~`; digits
   only; emoji (975 of them, each one code point, none told apart only by a
   detail); or symbols of your own.
2. **Upper and lower case** (when the alphabet has letters) - with case,
   `aB3` and `AB3` are two codes; without it a code read aloud or typed in
   capitals still works.
3. **Length**, and about how many links will be live at once.
4. **Guessing** - the number of codes, the bits, and how long somebody
   guessing from 10,000 addresses would need to find one live link, with
   filex holding each address to 100 wrong guesses a day. Under 45 bits the
   step does not go on and names the shortest length that would. Some
   starting points: letters and digits with case, 8 symbols (47.6 bits);
   without case, 9 (46.5); digits only, 14 (46.5); emoji, 5 (49.6).

   ![The setup wizard's Guessing step: 62 symbols, 9 in a code, 53.6 bits](docs/screenshots/setup-guessing.png)

5. **Summary.**

filex's own steps follow: the **address** (a base for the route `Short
links`) and **who may use it** (the app's four permissions below, per role
and per person).

The code rule (alphabet, case, length) holds until the app is set up again,
because changing it would break the codes already out. **Reconfigure**
erases every short link, after you have typed the app's name; removing the
app does the same. Nothing else needs it: the options below are settings.

## Settings

Admin → Plugins → Apps → **Short links** → **Settings**. A change holds from
the next call on: no Reconfigure, and no link is lost.

| Setting | What it decides |
|---|---|
| **Codes by hand** | whether a person holding *Choose a code by hand* may give a new short link a code of their own: in Get short link (share dialog, file request, My shares) and on the Short links page. A word is outside the 45-bit floor; only filex's miss limit holds a guesser back. |
| **Addresses outside filex** | whether a person holding *Shorten any address* may shorten a web address outside filex on the Short links page. |
| **Lifetime of a new short link** | no end, 30 days, 90 days or a year. **It applies to links made from then on:** a link keeps the end it was made with, so changing the lifetime ends no link and lengthens none. A short link of a filex link also ends when that link ends. |

A setting left unanswered keeps what the first setup said: 0.1.0's wizard
asked these three, and an upgrade changes nothing by itself. For a setup made
with 0.2.0 or later, an unanswered setting is off (no codes by hand, no
outside addresses, no end). Reconfigure keeps the settings.

![The Settings section of the app's page: Codes by hand and Addresses outside filex allowed, Lifetime of a new short link no end](docs/screenshots/settings.png)

## Permissions you hand out

| Permission | Default | What it allows |
|---|---|---|
| Get short links (`app.shortlink.use`) | every account that can change files | "Get short link" on the shares, file requests and uploads the person may make links for |
| Shorten any address (`app.shortlink.outside`) | administrators | shortening an address outside filex on the Short links page, when the **Addresses outside filex** setting allows it |
| Choose a code by hand (`app.shortlink.aliases`) | administrators | a code of one's own for a new short link: in Get short link (share dialog, file request, My shares; filex 0.64.0 or later) and on the Short links page, when the **Codes by hand** setting allows it. It does not need *Shorten any address*. |
| Manage every short link (`app.shortlink.manage`) | administrators | seeing every short link of the tenant, and switching off or deleting anybody's |

## What a visitor gets

- A live code: a redirect to the link it stands for.
- The code followed by `+` (`l.example.com/aB3x9kQ2z+`): a page that says
  where it goes, without going there. A filex link is named by what it
  shares, never by its address.
- Anything else - a code never made, deleted, switched off, expired, or whose
  filex link ended - is the **same** "not available" page. filex counts it
  against the visitor and holds back an address that keeps guessing.

A click is counted only when filex says a person opened the address: not a
chat's link preview, not a browser's prefetch, not the same visitor again
within a minute. filex writes the counts about once a second, so a count on
the page may be a second behind.

## The Short links page

Under **Apps** in the explorer's navigation (and in the admin panel, as in
the picture at the top): **My links** (each with its
clicks; switch one off or delete it), **Shorten an address** (for people the
setting and the permission allow) and, for people holding *Manage every short
link*, **Every link** of the tenant.

## Building

You need **Go 1.26** or newer (the toolchain `go.mod` pins, `go1.26.11`, is
downloaded by Go itself). The app imports filex's guest SDK,
`github.com/brf-tech/filex/backend/pkg/pluginkit`, and `go.mod` pins the
module filex 0.64.0 published (`github.com/brf-tech/filex/backend v0.64.0`),
so a fresh clone builds on its own. A module built with it still runs on
filex 0.60.0: a filex before 0.64.0 never sends a code and ignores the
answer that offers the field. `plugin.wasm`'s sha256 depends on that
exact SDK version and on the toolchain: moving to a newer filex means
`go get github.com/brf-tech/filex/backend@<tag>` and a new stamp. A release
build refuses a `replace` in `go.mod`.

```
bash scripts/test.sh            # gofmt, vet, the tests
bash scripts/build.sh           # the tests, then dist/plugin.wasm
bash scripts/build.sh --stamp   # before a release: the module's hash into filex-app.json
```

The tests run the app against `plugintest`, filex's fake host: its data with
the real host's rules (the tenant scope it cannot leave, conditional writes,
a visit that only reads and counts), every screen checked the way filex draws
it and in both languages.

## License

MIT - see [LICENSE](LICENSE).
