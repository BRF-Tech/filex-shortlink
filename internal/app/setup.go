package app

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/shortcode"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
)

// ── The setup wizard (the `setup` view, drawn by filex) ────────────────────
//
// One question a step, at most one primary button beside Back, every choice
// readable without a click (a `select` is a row of buttons). The answers ride
// in the surface's state until the last step writes them as the app's
// config; a wizard closed half-way decides nothing.

// The steps, in order. `case` is left out for an alphabet with no letters.
const (
	stepAlphabet = "alphabet"
	stepCase     = "case"
	stepLength   = "length"
	stepStrength = "strength"
	stepAliases  = "aliases"
	stepOutside  = "outside"
	stepLifetime = "lifetime"
	stepSummary  = "summary"
)

var stepLabels = map[string]wire.Text{
	stepAlphabet: t("Alphabet", "Alfabe"),
	stepCase:     t("Upper and lower case", "Büyük ve küçük harf"),
	stepLength:   t("Length", "Uzunluk"),
	stepStrength: t("Guessing", "Tahmin"),
	stepAliases:  t("Codes by hand", "Elle kod"),
	stepOutside:  t("Other addresses", "Diğer adresler"),
	stepLifetime: t("Lifetime", "Ömür"),
	stepSummary:  t("Summary", "Özet"),
}

// steps are the wizard's steps for these answers.
func steps(c Config) []string {
	out := []string{stepAlphabet}
	if hasLetters(c) {
		out = append(out, stepCase)
	}
	return append(out, stepLength, stepStrength, stepAliases, stepOutside, stepLifetime, stepSummary)
}

// hasLetters reports whether case can matter for the chosen alphabet.
func hasLetters(c Config) bool {
	switch c.Alphabet {
	case shortcode.PresetAlnum, shortcode.PresetURLSafe:
		return true
	case shortcode.PresetCustom:
		for _, r := range c.Custom {
			if unicode.ToLower(r) != unicode.ToUpper(r) {
				return true
			}
		}
	}
	return false
}

// setupView answers the wizard's events.
func (a *App) setupView(in *wire.ViewEventInput) (*wire.Surface, error) {
	c, step := a.wizardState(in)
	lang := in.Context.Locale
	values, _ := in.Data["values"].(map[string]any)
	switch {
	case in.Event == "open":
		return a.stepSurface(c, stepAlphabet, nil, lang), nil
	case in.ActionID == "back":
		return a.stepSurface(c, prev(c, step), nil, lang), nil
	case in.ActionID == "next":
		c, errs := applyStep(c, step, values)
		if len(errs) > 0 {
			return a.stepSurface(c, step, errs, lang), nil
		}
		if step == stepStrength && c.Check() != nil {
			return a.stepSurface(c, step, nil, lang), nil
		}
		if step == stepSummary {
			c.Done = true
			if err := c.Check(); err != nil {
				return a.stepSurface(c, stepStrength, nil, lang), nil
			}
			if err := a.saveConfig(c); err != nil {
				return nil, err
			}
			return &wire.Surface{
				Done:  true,
				Title: t("Short links are set up", "Kısa bağlantılar kuruldu"),
				Nodes: []wire.Node{{Type: "text", Props: map[string]any{"text": t(
					"The rule is saved. It holds until the app is set up again, which erases every short link.",
					"Kural kaydedildi. Uygulama yeniden kurulana kadar geçerlidir; yeniden kurulum her kısa bağlantıyı siler.")}}},
			}, nil
		}
		return a.stepSurface(c, next(c, step), nil, lang), nil
	}
	return a.stepSurface(c, step, nil, lang), nil
}

// wizardState reads the answers so far and the step the event came from:
// the surface's state, or - opening - the saved config, or the defaults.
func (a *App) wizardState(in *wire.ViewEventInput) (Config, string) {
	c := DefaultConfig()
	if saved, _, err := a.loadConfig(); err == nil && saved.Alphabet != "" {
		c = saved
		c.Done = false
	}
	step := stepAlphabet
	if in.Event == "open" || in.State == nil {
		return c, step
	}
	if s, ok := in.State["step"].(string); ok && stepLabels[s] != nil {
		step = s
	}
	if ans, ok := in.State["answers"].(map[string]any); ok {
		c = fromAnswers(c, ans)
	}
	return c, step
}

func toAnswers(c Config) map[string]any {
	return map[string]any{
		"alphabet": c.Alphabet, "custom": c.Custom, "case_sensitive": c.CaseSensitive,
		"length": c.Length, "expected_links": c.ExpectedLinks, "aliases": c.Aliases,
		"outside": c.Outside, "lifetime_days": c.LifetimeDays,
	}
}

func fromAnswers(c Config, ans map[string]any) Config {
	if v, ok := asString(ans["alphabet"]); ok {
		c.Alphabet = v
	}
	if v, ok := asString(ans["custom"]); ok {
		c.Custom = v
	}
	if v, ok := asBool(ans["case_sensitive"]); ok {
		c.CaseSensitive = v
	}
	if v, ok := asInt(ans["length"]); ok {
		c.Length = v
	}
	if v, ok := asInt(ans["expected_links"]); ok {
		c.ExpectedLinks = v
	}
	if v, ok := asBool(ans["aliases"]); ok {
		c.Aliases = v
	}
	if v, ok := asBool(ans["outside"]); ok {
		c.Outside = v
	}
	if v, ok := asInt(ans["lifetime_days"]); ok {
		c.LifetimeDays = v
	}
	return c
}

func index(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

func next(c Config, step string) string {
	list := steps(c)
	if i := index(list, step); i >= 0 && i+1 < len(list) {
		return list[i+1]
	}
	return stepSummary
}

func prev(c Config, step string) string {
	list := steps(c)
	if i := index(list, step); i > 0 {
		return list[i-1]
	}
	return stepAlphabet
}

// applyStep takes one step's answers, and the errors to show on it.
func applyStep(c Config, step string, values map[string]any) (Config, map[string]wire.Text) {
	errs := map[string]wire.Text{}
	switch step {
	case stepAlphabet:
		if v, ok := asString(values["alphabet"]); ok {
			c.Alphabet = v
		}
		if v, ok := asString(values["custom"]); ok {
			c.Custom = v
		}
		if c.Alphabet != shortcode.PresetCustom {
			c.Custom = ""
		}
		if _, err := shortcode.NewAlphabet(c.Alphabet, c.Custom, true); err != nil {
			key := "alphabet"
			if c.Alphabet == shortcode.PresetCustom {
				key = "custom"
			}
			errs[key] = alphabetError(err)
		}
		if !hasLetters(c) {
			c.CaseSensitive = true
		}
	case stepCase:
		if v, ok := asBool(values["case_sensitive"]); ok {
			c.CaseSensitive = v
		}
		if _, err := c.AlphabetOf(); err != nil {
			errs["case_sensitive"] = alphabetError(err)
		}
	case stepLength:
		n, ok := asInt(values["length"])
		if !ok || n < 1 || n > shortcode.MaxLength {
			errs["length"] = t(
				fmt.Sprintf("A length from 1 to %d symbols.", shortcode.MaxLength),
				fmt.Sprintf("1 ile %d sembol arasında bir uzunluk.", shortcode.MaxLength))
		} else {
			c.Length = n
		}
		e, ok := asInt(values["expected_links"])
		if !ok || e < 1 {
			errs["expected_links"] = t("A number of links, 1 or more.", "1 ya da daha fazla bağlantı sayısı.")
		} else {
			c.ExpectedLinks = e
		}
	case stepAliases:
		if v, ok := asBool(values["aliases"]); ok {
			c.Aliases = v
		}
	case stepOutside:
		if v, ok := asBool(values["outside"]); ok {
			c.Outside = v
		}
	case stepLifetime:
		n, ok := asInt(values["lifetime_days"])
		if !ok || index([]string{"0", "30", "90", "365"}, strconv.Itoa(n)) < 0 {
			errs["lifetime_days"] = t("Choose one of the lifetimes.", "Ömürlerden birini seçin.")
		} else {
			c.LifetimeDays = n
		}
	}
	if len(errs) == 0 {
		return c, nil
	}
	return c, errs
}

func alphabetError(err error) wire.Text {
	switch {
	case errors.Is(err, shortcode.ErrCollision):
		return t(
			"Two of these symbols are the same letter when case does not matter (a and A; i, ı, I and İ). Keep one of them, or let case matter.",
			"Bu sembollerden ikisi büyük/küçük harf fark etmediğinde aynı harftir (a ile A; i, ı, I ve İ). Birini bırakın ya da harf duyarlılığını açın.")
	case errors.Is(err, shortcode.ErrSymbol):
		return t(
			"A symbol is a letter, a digit, one of - . _ ~ or an emoji of the emoji alphabet; nothing that ends or changes an address (/ ? # % + &), no space.",
			"Sembol bir harf, bir rakam, - . _ ~ işaretlerinden biri ya da emoji alfabesinden bir emojidir; adresi bitiren ya da değiştiren hiçbir şey (/ ? # % + &) ve boşluk olamaz.")
	case errors.Is(err, shortcode.ErrCustomSymbols):
		return t(
			fmt.Sprintf("A custom alphabet has %d to %d symbols.", shortcode.MinCustomSymbols, shortcode.MaxCustomSymbols),
			fmt.Sprintf("Özel alfabe %d ile %d arasında sembol içerir.", shortcode.MinCustomSymbols, shortcode.MaxCustomSymbols))
	}
	return t("This alphabet cannot be used.", "Bu alfabe kullanılamaz.")
}

// stepSurface draws one step.
func (a *App) stepSurface(c Config, step string, errs map[string]wire.Text, lang string) *wire.Surface {
	list := steps(c)
	if index(list, step) < 0 {
		step = stepAlphabet
	}
	items := make([]map[string]any, 0, len(list))
	at := index(list, step)
	for i, s := range list {
		state := "todo"
		switch {
		case i < at:
			state = "done"
		case i == at:
			state = "active"
		}
		items = append(items, map[string]any{"id": s, "label": stepLabels[s], "state": state})
	}
	s := &wire.Surface{
		Title:  t("Set up short links", "Kısa bağlantıları kur"),
		State:  map[string]any{"step": step, "answers": toAnswers(c)},
		Nodes:  []wire.Node{{Type: "steps", Props: map[string]any{"items": items}}},
		Errors: errs,
	}
	nextLabel := t("Next", "İleri")
	nextOff := false
	switch step {
	case stepAlphabet:
		s.Nodes = append(s.Nodes, text(t(
			"Which symbols are codes made of? A larger alphabet makes a short code harder to guess.",
			"Kodlar hangi sembollerden oluşsun? Alfabe büyüdükçe kısa bir kodu tahmin etmek zorlaşır.")),
			form(
				wire.Field{Key: "alphabet", Type: "select", Label: "Alphabet", Required: true, Default: c.Alphabet,
					Options: alphabetOptions(), I18n: label(t("Alphabet", "Alfabe"))},
				wire.Field{Key: "custom", Type: "text", Label: "Your symbols", Default: c.Custom,
					Help:         "Type each symbol once; spaces and commas between them are ignored.",
					ShowWhen:     &wire.Condition{Key: "alphabet", Equals: []string{shortcode.PresetCustom}},
					RequiredWhen: &wire.Condition{Key: "alphabet", Equals: []string{shortcode.PresetCustom}},
					I18n: &wire.FieldI18n{
						Label: t("Your symbols", "Sembolleriniz"),
						Help:  t("Type each symbol once; spaces and commas between them are ignored.", "Her sembolü bir kez yazın; aralarındaki boşluklar ve virgüller yok sayılır."),
					}},
			))
	case stepCase:
		s.Nodes = append(s.Nodes, text(t(
			"Should aB3 and AB3 be two different codes? With case, the alphabet is larger and codes are shorter for the same strength; without it, a code read aloud or typed in capitals still works.",
			"aB3 ile AB3 iki farklı kod olsun mu? Harf duyarlılığıyla alfabe büyür ve aynı güç için kodlar kısalır; duyarlılık olmadan sesli okunan ya da büyük harfle yazılan bir kod yine çalışır.")),
			form(wire.Field{Key: "case_sensitive", Type: "bool", Style: "choice", Required: true, Label: "Upper and lower case are different symbols",
				Default: c.CaseSensitive, I18n: label(t("Upper and lower case are different symbols", "Büyük ve küçük harf farklı semboller"))}))
	case stepLength:
		def := c.Length
		if alpha, err := c.AlphabetOf(); err == nil && alpha.Bits(def) < shortcode.MinBits {
			def = alpha.MinLengthFor(shortcode.GoodBits)
		}
		min, max := 1, shortcode.MaxLength
		one := 1
		s.Nodes = append(s.Nodes, text(t(
			"How many symbols is a code? And about how many short links will be live at once? The next step shows how hard a code is to guess with these answers.",
			"Bir kod kaç sembol olsun? Aynı anda yaklaşık kaç kısa bağlantı açık olacak? Sonraki adım bu cevaplarla bir kodu tahmin etmenin ne kadar zor olduğunu gösterir.")),
			form(
				wire.Field{Key: "length", Type: "int", Label: "Symbols in a code", Required: true, Default: def, Min: &min, Max: &max,
					I18n: label(t("Symbols in a code", "Bir koddaki sembol sayısı"))},
				wire.Field{Key: "expected_links", Type: "int", Label: "Links live at once", Required: true, Default: c.ExpectedLinks, Min: &one,
					I18n: label(t("Links live at once", "Aynı anda açık bağlantı sayısı"))},
			))
	case stepStrength:
		nodes, ok := strengthNodes(c, lang)
		s.Nodes = append(s.Nodes, nodes...)
		nextOff = !ok
	case stepAliases:
		s.Nodes = append(s.Nodes, text(t(
			"May a person with the \"Choose a code by hand\" permission give a link a code of their own, such as l.example.com/offer? Such a code is a word: it is outside the guessing floor, and only the miss limit holds a guesser back.",
			"\"Kodu elle seçmek\" izni olan biri bir bağlantıya l.example.com/teklif gibi kendi kodunu verebilsin mi? Böyle bir kod bir kelimedir: tahmin tabanının dışındadır ve tahmin edeni yalnızca ıska sınırı durdurur.")),
			form(wire.Field{Key: "aliases", Type: "bool", Style: "choice", Required: true, Label: "Allow codes chosen by hand",
				Default: c.Aliases, I18n: label(t("Allow codes chosen by hand", "Elle seçilen kodlara izin ver"))}))
	case stepOutside:
		s.Nodes = append(s.Nodes, text(t(
			"May a person with the \"Shorten any address\" permission shorten a web address outside filex on the Short links page? Without it, only filex's own links are shortened. A short address on your domain can be sent anywhere.",
			"\"Herhangi bir adresi kısaltmak\" izni olan biri Kısa bağlantılar sayfasında filex dışındaki bir web adresini kısaltabilsin mi? İzin verilmezse yalnızca filex'in kendi bağlantıları kısaltılır. Alan adınızdaki kısa adres her yere gönderilebilir.")),
			form(wire.Field{Key: "outside", Type: "bool", Style: "choice", Required: true, Label: "Allow addresses outside filex",
				Default: c.Outside, I18n: label(t("Allow addresses outside filex", "filex dışındaki adreslere izin ver"))}))
	case stepLifetime:
		s.Nodes = append(s.Nodes, text(t(
			"How long does a new short link live? A short link of a filex link also ends when that link ends.",
			"Yeni bir kısa bağlantı ne kadar yaşasın? Bir filex bağlantısının kısa bağlantısı o bağlantı sona erdiğinde de biter.")),
			form(wire.Field{Key: "lifetime_days", Type: "select", Label: "Lifetime", Required: true, Default: strconv.Itoa(c.LifetimeDays),
				Options: lifetimeOptions(), I18n: label(t("Lifetime", "Ömür"))}))
	case stepSummary:
		s.Nodes = append(s.Nodes, summaryNodes(c, lang)...)
		nextLabel = t("Finish", "Bitir")
	}
	if at > 0 {
		s.Actions = append(s.Actions, wire.SurfaceAction{ID: "back", Label: t("Back", "Geri")})
	}
	s.Actions = append(s.Actions, wire.SurfaceAction{ID: "next", Label: nextLabel, Primary: true, Disabled: nextOff})
	return s
}

func text(tx wire.Text) wire.Node {
	return wire.Node{Type: "text", Props: map[string]any{"text": tx}}
}

func tone(tx wire.Text, tone string) wire.Node {
	return wire.Node{Type: "text", Props: map[string]any{"text": tx, "tone": tone}}
}

func form(fields ...wire.Field) wire.Node {
	return wire.Node{Type: "form", Props: map[string]any{"fields": fields}}
}

func label(l wire.Text) *wire.FieldI18n { return &wire.FieldI18n{Label: l} }

func opt(value string, l wire.Text) wire.FieldOption {
	return wire.FieldOption{Value: value, Label: l["en"], LabelI18n: l}
}

func alphabetOptions() []wire.FieldOption {
	return []wire.FieldOption{
		opt(shortcode.PresetAlnum, t("Letters and digits", "Harfler ve rakamlar")),
		opt(shortcode.PresetURLSafe, t("Letters, digits and - . _ ~", "Harfler, rakamlar ve - . _ ~")),
		opt(shortcode.PresetDigits, t("Digits only", "Yalnızca rakamlar")),
		opt(shortcode.PresetEmoji, t("Emoji", "Emojiler")),
		opt(shortcode.PresetCustom, t("My own symbols", "Kendi sembollerim")),
	}
}

func lifetimeOptions() []wire.FieldOption {
	return []wire.FieldOption{
		opt("0", t("No end", "Sonsuz")),
		opt("30", t("30 days", "30 gün")),
		opt("90", t("90 days", "90 gün")),
		opt("365", t("1 year", "1 yıl")),
	}
}

// strengthNodes say how hard a code of this rule is to guess, and whether the
// rule may be kept.
func strengthNodes(c Config, lang string) ([]wire.Node, bool) {
	alpha, err := c.AlphabetOf()
	if err != nil {
		return []wire.Node{tone(alphabetError(err), "danger")}, false
	}
	bits := alpha.Bits(c.Length)
	days := shortcode.GuessDays(bits, c.ExpectedLinks, shortcode.ModelAttackerAddresses)
	links := c.ExpectedLinks
	if links < 1 {
		links = shortcode.ModelLiveLinks
	}
	nodes := []wire.Node{
		text(t(
			fmt.Sprintf("%s symbols, %d in a code: %s codes (%.1f bits).", number(alpha.Size(), "en"), c.Length, keyspace(bits, "en"), bits),
			fmt.Sprintf("%s sembol, kodda %d tane: %s kod (%s bit).", number(alpha.Size(), "tr"), c.Length, keyspace(bits, "tr"), decimal(bits, "tr")))),
		text(t(
			fmt.Sprintf("Somebody guessing from %s addresses, each held back by filex after %d wrong guesses a day, finds one of %s live links in %s on average.",
				number(shortcode.ModelAttackerAddresses, "en"), shortcode.MissesPerDay, number(links, "en"), duration(days, "en")),
			fmt.Sprintf("Her biri günde %d yanlış tahminden sonra filex tarafından durdurulan %s adresten tahmin yürüten biri, açık %s bağlantıdan birini ortalama %s bulur.",
				shortcode.MissesPerDay, number(shortcode.ModelAttackerAddresses, "tr"), number(links, "tr"), duration(days, "tr")))),
	}
	if bits < shortcode.MinBits {
		need := alpha.MinLengthFor(shortcode.MinBits)
		nodes = append(nodes, tone(t(
			fmt.Sprintf("This is under the floor of %d bits: such a code can be found by guessing. With this alphabet a code needs at least %d symbols; go back and make it longer, or choose a larger alphabet.", shortcode.MinBits, need),
			fmt.Sprintf("Bu, %d bitlik tabanın altında: böyle bir kod tahminle bulunabilir. Bu alfabeyle bir kodun en az %d sembolü olmalı; geri dönüp uzatın ya da daha büyük bir alfabe seçin.", shortcode.MinBits, need)), "danger"))
		return nodes, false
	}
	if bits < shortcode.GoodBits {
		nodes = append(nodes, tone(t(
			fmt.Sprintf("Allowed, but under %d bits: a longer code costs little and holds out much longer.", shortcode.GoodBits),
			fmt.Sprintf("İzinli, ama %d bitin altında: daha uzun bir kodun maliyeti azdır, dayanması çok daha uzun sürer.", shortcode.GoodBits)), "info"))
	}
	return nodes, true
}

func summaryNodes(c Config, lang string) []wire.Node {
	alpha, _ := c.AlphabetOf()
	yes := func(b bool) wire.Text {
		if b {
			return t("yes", "evet")
		}
		return t("no", "hayır")
	}
	var alphaName wire.Text
	for _, o := range alphabetOptions() {
		if o.Value == c.Alphabet {
			alphaName = o.LabelI18n
		}
	}
	var life wire.Text
	for _, o := range lifetimeOptions() {
		if o.Value == strconv.Itoa(c.LifetimeDays) {
			life = o.LabelI18n
		}
	}
	caseText := yes(c.CaseSensitive)
	if !hasLetters(c) {
		caseText = t("does not apply", "geçerli değil")
	}
	line := func(en, tr string, v wire.Text) wire.Node {
		return text(t(en+": "+v["en"], tr+": "+v["tr"]))
	}
	return []wire.Node{
		text(t("This rule holds until the app is set up again, which erases every short link.",
			"Bu kural uygulama yeniden kurulana kadar geçerlidir; yeniden kurulum her kısa bağlantıyı siler.")),
		line("Alphabet", "Alfabe", alphaName),
		line("Upper and lower case different", "Büyük ve küçük harf farklı", caseText),
		line("Symbols in a code", "Bir koddaki sembol sayısı", t(strconv.Itoa(c.Length), strconv.Itoa(c.Length))),
		line("Strength", "Güç", t(decimal(alpha.Bits(c.Length), "en")+" bits", decimal(alpha.Bits(c.Length), "tr")+" bit")),
		line("Codes chosen by hand", "Elle seçilen kodlar", yes(c.Aliases)),
		line("Addresses outside filex", "filex dışındaki adresler", yes(c.Outside)),
		line("Lifetime", "Ömür", life),
	}
}

// number writes n with the language's thousands separator.
func number(n int, lang string) string {
	s := strconv.Itoa(n)
	sep := ","
	if lang == "tr" {
		sep = "."
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// decimal writes x with one decimal, the language's decimal mark.
func decimal(x float64, lang string) string {
	s := strconv.FormatFloat(x, 'f', 1, 64)
	if lang == "tr" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// keyspace is 2^bits as a person reads it: the number, or m × 10^e.
func keyspace(bits float64, lang string) string {
	if bits < 40 {
		return number(int(math.Round(math.Exp2(bits))), lang)
	}
	l := bits * math.Log10(2)
	e := math.Floor(l)
	m := math.Pow(10, l-e)
	ms := strconv.FormatFloat(m, 'f', 1, 64)
	if lang == "tr" {
		ms = strings.Replace(ms, ".", ",", 1)
	}
	return fmt.Sprintf("%s × 10^%d", ms, int(e))
}

// duration is a number of days as a person reads it.
func duration(days float64, lang string) string {
	tr := lang == "tr"
	switch {
	case math.IsInf(days, 1) || days > 365e6:
		if tr {
			return "bir milyon yıldan uzun sürede"
		}
		return "more than a million years"
	case days < 1:
		if tr {
			return "bir günden kısa sürede"
		}
		return "less than a day"
	case days < 730:
		n := int(math.Round(days))
		if tr {
			return fmt.Sprintf("yaklaşık %s günde", number(n, "tr"))
		}
		return fmt.Sprintf("about %s days", number(n, "en"))
	}
	n := int(math.Round(days / 365))
	if tr {
		return fmt.Sprintf("yaklaşık %s yılda", number(n, "tr"))
	}
	return fmt.Sprintf("about %s years", number(n, "en"))
}

// The values of a form arrive as JSON: strings, numbers (float64), bools.

func asString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func asBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case string:
		switch b {
		case "true", "yes":
			return true, true
		case "false", "no":
			return false, true
		}
	}
	return false, false
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n != math.Trunc(n) || math.Abs(n) > 1e12 {
			return 0, false
		}
		return int(n), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}
