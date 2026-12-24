package main

// Reading a rendered line back as the text a person typed.
//
// A transcript line can carry three things that are not text: colour and style
// escapes, the invisible mark that names a picture, and the placeholder cells a
// kitty terminal draws a picture under. Copy, selection, search and copy mode all
// work on the text, so they go through here first. A placeholder cell becomes one
// space: the line keeps its columns, and no clipboard grows a rune nobody can see.

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// imageMarkPattern is the invisible marks a frame can carry, with their payload: the
// one that names a picture, and the one that only says a row has changed.
var imageMarkPattern = regexp.MustCompile("\x1b\\]737[89];[^\x07]*\x07")

// diacriticSet is the row and column table, for asking whether a rune belongs to the
// placeholder in front of it.
var diacriticSet = func() map[rune]bool {
	set := make(map[rune]bool, len(diacritics))
	for _, r := range diacritics {
		set[r] = true
	}
	return set
}()

// plainText is a rendered line as text: no escapes, no marks, one space per
// placeholder cell. Tabs are left alone, since nothing in the transcript emits one.
func plainText(line string) string {
	line = imageMarkPattern.ReplaceAllString(line, "")
	line = ansi.Strip(line)
	if !strings.ContainsRune(line, placeholderRune) {
		return line
	}
	rs := []rune(line)
	var b strings.Builder
	b.Grow(len(rs))
	for i := 0; i < len(rs); i++ {
		if rs[i] != placeholderRune {
			b.WriteRune(rs[i])
			continue
		}
		// the row and column diacritics belong to this cell, not to the text
		for i+1 < len(rs) && diacriticSet[rs[i+1]] {
			i++
		}
		b.WriteRune(' ')
	}
	return b.String()
}

// imageCells marks the display columns a placeholder cell occupies, so a selection
// can leave them alone: reverse video changes the foreground colour, and the kitty
// placeholder reads the image id from exactly that.
func imageCells(line string) []bool {
	if !strings.ContainsRune(line, placeholderRune) {
		return nil
	}
	plain := imageMarkPattern.ReplaceAllString(line, "")
	plain = ansi.Strip(plain)
	var out []bool
	rs := []rune(plain)
	for i := 0; i < len(rs); i++ {
		cell := rs[i] == placeholderRune
		if cell {
			for i+1 < len(rs) && diacriticSet[rs[i+1]] {
				i++
			}
		}
		for range max(1, ansi.StringWidth(string(rs[i]))) {
			out = append(out, cell)
		}
	}
	return out
}
