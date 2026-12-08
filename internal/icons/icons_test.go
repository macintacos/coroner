package icons_test

import (
	"github.com/charmbracelet/x/ansi"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/icons"
)

var _ = Describe("Icons", func() {
	It("gives every kind a glyph one cell wide and an emoji two cells wide", func() {
		for _, k := range icons.Kinds() {
			Expect(ansi.StringWidth(icons.Glyphs.Icon(k))).To(Equal(1), "glyph %d", k)
			Expect(ansi.StringWidth(icons.Emoji.Icon(k))).To(Equal(2), "emoji %d", k)
		}
	})

	It("gives every kind a different icon within a set", func() {
		for _, set := range []icons.Set{icons.Glyphs, icons.Emoji} {
			seen := map[string]icons.Kind{}
			for _, k := range icons.Kinds() {
				Expect(seen).NotTo(HaveKey(set.Icon(k)), "kind %d", k)
				seen[set.Icon(k)] = k
			}
		}
	})

	It("draws rounded caps only with glyphs", func() {
		left, right := icons.Glyphs.Caps()
		Expect([]string{left, right}).To(Equal([]string{"\ue0b6", "\ue0b4"}))
		left, right = icons.Emoji.Caps()
		Expect([]string{left, right}).To(Equal([]string{"", ""}))
	})
})
