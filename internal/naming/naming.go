// Package naming turns post titles into safe, readable Windows file names.
package naming

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
)

var invalid = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1F]`)
var spaces = regexp.MustCompile(`\s+`)

var reserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// Sanitize makes a string safe for a Windows file or folder name.
func Sanitize(s string) string {
	s = invalid.ReplaceAllString(s, " ")
	s = spaces.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ". ")
	if reserved[strings.ToUpper(s)] {
		s = "_" + s
	}
	if len([]rune(s)) > 120 {
		s = string([]rune(s)[:120])
	}
	return s
}

// Romanize converts kana to Hepburn romaji. Kanji and other scripts are kept.
func Romanize(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i := 0; i < len(rs); i++ {
		r := toHiragana(rs[i])
		if r == 'っ' {
			if i+1 < len(rs) {
				if tok, adv := token(rs, i+1); tok != "" {
					b.WriteString(doubleConsonant(tok))
					b.WriteString(tok)
					i += 1 + adv
					continue
				}
			}
			continue
		}
		if r == 'ー' {
			b.WriteString(lastVowel(b.String()))
			continue
		}
		if tok, adv := token(rs, i); tok != "" {
			b.WriteString(tok)
			i += adv
			continue
		}
		b.WriteRune(rs[i])
	}
	return b.String()
}

// Title prepares a post title: romaji where possible, then sanitized.
func Title(s string) string {
	out := Sanitize(Romanize(s))
	if out == "" {
		out = "post"
	}
	if !hasASCII(out) {
		out = "post"
	}
	return out
}

// PostFolder builds "<date> - <title> [<id>]".
func PostFolder(published, title, id string) string {
	date := published
	if len(date) >= 10 {
		date = date[:10]
		if _, err := time.Parse("2006-01-02", date); err != nil {
			date = ""
		}
	} else {
		date = ""
	}
	t := Title(title)
	parts := []string{}
	if date != "" {
		parts = append(parts, date)
	}
	parts = append(parts, t)
	folder := Sanitize(strings.Join(parts, " - "))
	if id != "" {
		folder = Sanitize(fmt.Sprintf("%s [%s]", folder, id))
	}
	return folder
}

// FileName builds "<NN> - <name>.<ext>".
func FileName(index int, name string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	base := strings.TrimSuffix(name, path.Ext(name))
	base = Sanitize(Romanize(base))
	if base == "" {
		base = "file"
	}
	if ext == "" {
		return fmt.Sprintf("%02d - %s", index, base)
	}
	return fmt.Sprintf("%02d - %s.%s", index, base, ext)
}

// Unique makes a name unique within a set by appending a counter.
func Unique(name string, used map[string]bool) string {
	if !used[name] {
		used[name] = true
		return name
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

func hasASCII(s string) bool {
	for _, r := range s {
		if r < 128 && ((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return true
		}
	}
	return false
}

func toHiragana(r rune) rune {
	if r >= 0x30A1 && r <= 0x30F6 {
		return r - 0x60
	}
	return r
}

var kana = map[rune]string{
	'あ': "a", 'い': "i", 'う': "u", 'え': "e", 'お': "o",
	'か': "ka", 'き': "ki", 'く': "ku", 'け': "ke", 'こ': "ko",
	'さ': "sa", 'し': "shi", 'す': "su", 'せ': "se", 'そ': "so",
	'た': "ta", 'ち': "chi", 'つ': "tsu", 'て': "te", 'と': "to",
	'な': "na", 'に': "ni", 'ぬ': "nu", 'ね': "ne", 'の': "no",
	'は': "ha", 'ひ': "hi", 'ふ': "fu", 'へ': "he", 'ほ': "ho",
	'ま': "ma", 'み': "mi", 'む': "mu", 'め': "me", 'も': "mo",
	'や': "ya", 'ゆ': "yu", 'よ': "yo",
	'ら': "ra", 'り': "ri", 'る': "ru", 'れ': "re", 'ろ': "ro",
	'わ': "wa", 'を': "o", 'ん': "n",
	'が': "ga", 'ぎ': "gi", 'ぐ': "gu", 'げ': "ge", 'ご': "go",
	'ざ': "za", 'じ': "ji", 'ず': "zu", 'ぜ': "ze", 'ぞ': "zo",
	'だ': "da", 'ぢ': "ji", 'づ': "zu", 'で': "de", 'ど': "do",
	'ば': "ba", 'び': "bi", 'ぶ': "bu", 'べ': "be", 'ぼ': "bo",
	'ぱ': "pa", 'ぴ': "pi", 'ぷ': "pu", 'ぺ': "pe", 'ぽ': "po",
	'ゔ': "vu",
	'ぁ': "a", 'ぃ': "i", 'ぅ': "u", 'ぇ': "e", 'ぉ': "o",
	'ゃ': "ya", 'ゅ': "yu", 'ょ': "yo", 'ゎ': "wa",
}

var digraphs = map[string]string{
	"きゃ": "kya", "きゅ": "kyu", "きょ": "kyo",
	"しゃ": "sha", "しゅ": "shu", "しょ": "sho",
	"ちゃ": "cha", "ちゅ": "chu", "ちょ": "cho",
	"にゃ": "nya", "にゅ": "nyu", "にょ": "nyo",
	"ひゃ": "hya", "ひゅ": "hyu", "ひょ": "hyo",
	"みゃ": "mya", "みゅ": "myu", "みょ": "myo",
	"りゃ": "rya", "りゅ": "ryu", "りょ": "ryo",
	"ぎゃ": "gya", "ぎゅ": "gyu", "ぎょ": "gyo",
	"じゃ": "ja", "じゅ": "ju", "じょ": "jo",
	"びゃ": "bya", "びゅ": "byu", "びょ": "byo",
	"ぴゃ": "pya", "ぴゅ": "pyu", "ぴょ": "pyo",
	"ふぁ": "fa", "ふぃ": "fi", "ふぇ": "fe", "ふぉ": "fo",
	"てぃ": "ti", "でぃ": "di", "とぅ": "tu", "どぅ": "du",
	"うぇ": "we", "うぃ": "wi", "うぉ": "wo",
	"ゔぁ": "va", "ゔぃ": "vi", "ゔぇ": "ve", "ゔぉ": "vo",
}

// token returns the romaji for the kana at rs[i] and how many extra runes it consumed.
func token(rs []rune, i int) (string, int) {
	r := toHiragana(rs[i])
	if i+1 < len(rs) {
		pair := string([]rune{r, toHiragana(rs[i+1])})
		if v, ok := digraphs[pair]; ok {
			return v, 1
		}
	}
	if v, ok := kana[r]; ok {
		return v, 0
	}
	return "", 0
}

func doubleConsonant(tok string) string {
	if strings.HasPrefix(tok, "ch") {
		return "t"
	}
	if tok == "" {
		return ""
	}
	return string(tok[0])
}

func lastVowel(s string) string {
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case 'a', 'e', 'i', 'o', 'u':
			return string(s[i])
		}
	}
	return ""
}
