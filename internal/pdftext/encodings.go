package pdftext

import (
	"strconv"
	"strings"
	"sync"
)

// The codes of a simple font, when it does not say what they mean itself.

// win is WinAnsiEncoding: Latin-1, with these from 0x80.
const win80 = "€•‚ƒ„…†‡ˆ‰Š‹Œ•Ž••‘’“”•–—˜™š›œ•žŸ"

// mac80 is MacRomanEncoding from 0x80.
const mac80 = "ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ"

// standard is StandardEncoding where it is not ASCII.
var standard = map[byte]rune{
	0x27: '’', 0x60: '‘',
	0xA1: '¡', 0xA2: '¢', 0xA3: '£', 0xA4: '⁄', 0xA5: '¥', 0xA6: 'ƒ', 0xA7: '§', 0xA8: '¤', 0xA9: '\'', 0xAA: '“', 0xAB: '«',
	0xAC: '‹', 0xAD: '›', 0xAE: 'ﬁ', 0xAF: 'ﬂ', 0xB1: '–', 0xB2: '†', 0xB3: '‡', 0xB4: '·', 0xB6: '¶', 0xB7: '•', 0xB8: '‚',
	0xB9: '„', 0xBA: '”', 0xBB: '»', 0xBC: '…', 0xBD: '‰', 0xBF: '¿', 0xC1: '`', 0xC2: '´', 0xC3: 'ˆ', 0xC4: '˜', 0xC5: '¯',
	0xC6: '˘', 0xC7: '˙', 0xC8: '¨', 0xCA: '˚', 0xCB: '¸', 0xCD: '˝', 0xCE: '˛', 0xCF: 'ˇ', 0xD0: '—', 0xE1: 'Æ', 0xE3: 'ª',
	0xE8: 'Ł', 0xE9: 'Ø', 0xEA: 'Œ', 0xEB: 'º', 0xF1: 'æ', 0xF5: 'ı', 0xF8: 'ł', 0xF9: 'ø', 0xFA: 'œ', 0xFB: 'ß',
}

// symbolLetters are the letters of the Symbol font, from A and from a.
const (
	symbolUpper = "ΑΒΧΔΕΦΓΗΙϑΚΛΜΝΟΠΘΡΣΤΥςΩΞΨΖ"
	symbolLower = "αβχδεφγηιϕκλµνοπθρστυϖωξψζ"
)

var symbolRest = map[byte]rune{
	0xA3: '≤', 0xA5: '∞', 0xAB: '↔', 0xAC: '←', 0xAD: '↑', 0xAE: '→', 0xAF: '↓', 0xB0: '°', 0xB1: '±', 0xB3: '≥', 0xB4: '×',
	0xB5: '∝', 0xB6: '∂', 0xB7: '•', 0xB8: '÷', 0xB9: '≠', 0xBA: '≡', 0xBB: '≈', 0xBC: '…', 0xC5: '⊕', 0xC7: '∩', 0xC8: '∪',
	0xCE: '∈', 0xD1: '∇', 0xD5: '∏', 0xD6: '√', 0xD7: '⋅', 0xD8: '¬', 0xE5: '∑', 0xF2: '∫',
}

// baseCodes is what the 256 codes of a named encoding mean.
func baseCodes(which name) (out [256]string) {
	for c := 0x20; c < 0x7F; c++ {
		out[c] = string(rune(c))
	}
	switch which {
	case "MacRomanEncoding":
		at := 0x80
		for _, r := range mac80 {
			if at == 0xF0 { // Apple's own mark, which has no letter
				at++
			}
			out[at] = string(r)
			at++
		}
	case "StandardEncoding":
		for c, r := range standard {
			out[c] = string(r)
		}
	case "Symbol":
		up, low := []rune(symbolUpper), []rune(symbolLower)
		for i := 0; i < 26; i++ {
			out['A'+i], out['a'+i] = string(up[i]), string(low[i])
		}
		for c, r := range symbolRest {
			out[c] = string(r)
		}
	case "ZapfDingbats":
		for c := range out {
			if out[c] != "" && c != ' ' {
				out[c] = "•"
			}
		}
	default:
		at := 0x80
		for _, r := range win80 {
			out[at] = string(r)
			at++
		}
		for c := 0xA0; c < 0x100; c++ {
			out[c] = string(rune(c))
		}
	}
	return out
}

// glyphList names the glyphs of the Latin and Greek fonts, and the signs
// they come with, after Adobe's list. A name of one letter is that letter.
const glyphList = `space   exclam ! quotedbl " numbersign # dollar $ percent % ampersand & quotesingle ' quoteright ’ parenleft ( parenright )
asterisk * plus + comma , hyphen - period . slash / zero 0 one 1 two 2 three 3 four 4 five 5 six 6 seven 7 eight 8 nine 9 colon : semicolon ;
less < equal = greater > question ? at @ bracketleft [ backslash \ bracketright ] asciicircum ^ underscore _ grave ` + "` quoteleft ‘ braceleft { bar | braceright } asciitilde ~" + `
exclamdown ¡ cent ¢ sterling £ currency ¤ yen ¥ brokenbar ¦ section § dieresis ¨ copyright © ordfeminine ª guillemotleft « logicalnot ¬ registered ® macron ¯
degree ° plusminus ± twosuperior ² threesuperior ³ acute ´ mu µ paragraph ¶ periodcentered · middot · cedilla ¸ onesuperior ¹ ordmasculine º guillemotright »
onequarter ¼ onehalf ½ threequarters ¾ questiondown ¿ Agrave À Aacute Á Acircumflex Â Atilde Ã Adieresis Ä Aring Å AE Æ Ccedilla Ç Egrave È Eacute É
Ecircumflex Ê Edieresis Ë Igrave Ì Iacute Í Icircumflex Î Idieresis Ï Eth Ð Ntilde Ñ Ograve Ò Oacute Ó Ocircumflex Ô Otilde Õ Odieresis Ö multiply ×
Oslash Ø Ugrave Ù Uacute Ú Ucircumflex Û Udieresis Ü Yacute Ý Thorn Þ germandbls ß agrave à aacute á acircumflex â atilde ã adieresis ä aring å ae æ
ccedilla ç egrave è eacute é ecircumflex ê edieresis ë igrave ì iacute í icircumflex î idieresis ï eth ð ntilde ñ ograve ò oacute ó ocircumflex ô otilde õ
odieresis ö divide ÷ oslash ø ugrave ù uacute ú ucircumflex û udieresis ü yacute ý thorn þ ydieresis ÿ
Amacron Ā amacron ā Abreve Ă abreve ă Aogonek Ą aogonek ą Cacute Ć cacute ć Ccaron Č ccaron č Dcaron Ď dcaron ď Dcroat Đ dcroat đ Emacron Ē emacron ē
Edotaccent Ė edotaccent ė Eogonek Ę eogonek ę Ecaron Ě ecaron ě Gbreve Ğ gbreve ğ Gcommaaccent Ģ gcommaaccent ģ Imacron Ī imacron ī Iogonek Į iogonek į
Idotaccent İ dotlessi ı dotlessj ȷ Kcommaaccent Ķ kcommaaccent ķ Lacute Ĺ lacute ĺ Lcommaaccent Ļ lcommaaccent ļ Lcaron Ľ lcaron ľ Lslash Ł lslash ł
Nacute Ń nacute ń Ncommaaccent Ņ ncommaaccent ņ Ncaron Ň ncaron ň Omacron Ō omacron ō Ohungarumlaut Ő ohungarumlaut ő OE Œ oe œ Racute Ŕ racute ŕ
Rcommaaccent Ŗ rcommaaccent ŗ Rcaron Ř rcaron ř Sacute Ś sacute ś Scedilla Ş scedilla ş Scaron Š scaron š Scommaaccent Ș scommaaccent ș Tcommaaccent Ţ
tcommaaccent ţ Tcaron Ť tcaron ť Umacron Ū umacron ū Uring Ů uring ů Uhungarumlaut Ű uhungarumlaut ű Uogonek Ų uogonek ų Ydieresis Ÿ Zacute Ź zacute ź
Zdotaccent Ż zdotaccent ż Zcaron Ž zcaron ž florin ƒ circumflex ˆ caron ˇ breve ˘ dotaccent ˙ ring ˚ ogonek ˛ tilde ˜ hungarumlaut ˝
Alpha Α Beta Β Gamma Γ Delta ∆ Epsilon Ε Zeta Ζ Eta Η Theta Θ Iota Ι Kappa Κ Lambda Λ Mu Μ Nu Ν Xi Ξ Omicron Ο Pi Π Rho Ρ Sigma Σ Tau Τ Upsilon Υ
Phi Φ Chi Χ Psi Ψ Omega Ω alpha α beta β gamma γ delta δ epsilon ε epsilon1 ϵ zeta ζ eta η theta θ theta1 ϑ iota ι kappa κ lambda λ nu ν xi ξ omicron ο
pi π rho ρ sigma σ sigma1 ς tau τ upsilon υ phi φ phi1 ϕ chi χ psi ψ omega ω
endash – emdash — quotesinglbase ‚ quotedblleft “ quotedblright ” quotedblbase „ dagger † daggerdbl ‡ bullet • ellipsis … perthousand ‰ guilsinglleft ‹
guilsinglright › fraction ⁄ Euro € euro € trademark ™ minus − partialdiff ∂ product ∏ summation ∑ radical √ infinity ∞ integral ∫ approxequal ≈ notequal ≠
lessequal ≤ greaterequal ≥ lozenge ◊ arrowleft ← arrowup ↑ arrowright → arrowdown ↓ arrowboth ↔ element ∈ intersection ∩ union ∪ equivalence ≡ similar ∼
proportional ∝ gradient ∇ dotmath ⋅ asteriskmath ∗ periodinferior . commaaccent , numero № check ✓ checkmark ✓ filledbox ■ H18073 ■ square □ circle ○
ff ﬀ fi ﬁ fl ﬂ ffi ﬃ ffl ﬄ nbspace   nonbreakingspace   sfthyphen ­ softhyphen ­ visiblespace   Germandbls ẞ`

var glyphs = sync.OnceValue(func() map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(glyphList, "\n") {
		for line != "" {
			at := strings.IndexByte(line, ' ')
			if at < 0 {
				break
			}
			r := []rune(line[at+1:])[0]
			out[line[:at]] = string(r)
			line = strings.TrimPrefix(line[at+1+len(string(r)):], " ")
		}
	}
	return out
})

// glyphText is the letters a glyph's name stands for, or nothing.
func glyphText(n string) string {
	if n == "" || n == ".notdef" {
		return ""
	}
	if s, ok := glyphs()[n]; ok {
		return s
	}
	if at := strings.IndexByte(n, '.'); at > 0 { // a.sc, one.oldstyle
		return glyphText(n[:at])
	}
	if len(n) == 1 {
		return n
	}
	if strings.Contains(n, "_") { // f_f_i
		out := ""
		for _, part := range strings.Split(n, "_") {
			t := glyphText(part)
			if t == "" {
				return ""
			}
			out += t
		}
		return out
	}
	if h, ok := strings.CutPrefix(n, "uni"); ok && len(h) >= 4 && len(h)%4 == 0 {
		var units []uint16
		for ; h != ""; h = h[4:] {
			c, err := strconv.ParseUint(h[:4], 16, 16)
			if err != nil {
				return ""
			}
			units = append(units, uint16(c))
		}
		return utf16Text(units)
	}
	if h, ok := strings.CutPrefix(n, "u"); ok && len(h) >= 4 && len(h) <= 6 {
		if c, err := strconv.ParseUint(h, 16, 32); err == nil && c <= 0x10FFFF {
			return string(rune(c))
		}
	}
	return ""
}
