package vocab

import "strings"

var inflectionSuffixes = []string{"'s", "s", "es", "ed", "d", "ing", "er", "ers", "ly"}

func isDifferentWord(hit transcriptNgram, entry []string) bool {
	if hit.end-hit.start != 1 {
		return false
	}
	heard := strings.ToLower(strings.TrimSpace(hit.text))
	heardSyllables := syllableCount(dropSilentE(heard))
	mostSyllables := 0
	for _, form := range entry {
		f := strings.ToLower(strings.TrimSpace(form))
		if len([]rune(f)) < vocabMinFormLength {
			continue
		}
		if isInflectionOf(heard, f) {
			return true
		}
		if n := syllableCount(f); n > mostSyllables {
			mostSyllables = n
		}
	}
	return mostSyllables > 0 && heardSyllables > mostSyllables
}

func isInflectionOf(heard, form string) bool {
	rest, ok := strings.CutPrefix(heard, form)
	if !ok || rest == "" {
		return false
	}
	for _, s := range inflectionSuffixes {
		if rest == s {
			return true
		}
	}
	return false
}

func dropSilentE(s string) string {
	key := []rune(letterKey(s))
	if n := len(key); n > 3 && key[n-1] == 'e' && !isSyllableVowel(key[n-2], n-2) && key[n-2] != 'l' {
		return string(key[:n-1])
	}
	return string(key)
}

func syllableCount(s string) int {
	key := []rune(letterKey(s))
	count := 0
	inVowel := false
	for i, r := range key {
		v := isSyllableVowel(r, i)
		if v && !inVowel {
			count++
		}
		inVowel = v
	}
	return count
}

func isSyllableVowel(r rune, i int) bool {
	return isFoldableVowel(r) || (r == 'y' && i > 0)
}
