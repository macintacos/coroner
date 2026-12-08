package icons_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/macintacos/coroner/internal/icons"
)

func env(pairs map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := pairs[key]
		return value, ok
	}
}

var _ = DescribeTable("Detect",
	func(pairs map[string]string, want icons.Set) {
		Expect(icons.Detect(env(pairs))).To(Equal(want))
	},
	Entry("Ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, icons.Glyphs),
	Entry("WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm"}, icons.Glyphs),

	Entry("Terminal.app", map[string]string{"TERM_PROGRAM": "Apple_Terminal"}, icons.Emoji),
	Entry("iTerm2", map[string]string{"TERM_PROGRAM": "iTerm.app"}, icons.Emoji),
	Entry("VS Code", map[string]string{"TERM_PROGRAM": "vscode"}, icons.Emoji),
	Entry("tmux inside Ghostty", map[string]string{"TERM_PROGRAM": "tmux", "TMUX": "/tmp/tmux-501/default,1,0", "TERM": "tmux-256color"}, icons.Emoji),
	Entry("an old tmux that keeps Ghostty's TERM_PROGRAM", map[string]string{"TERM_PROGRAM": "ghostty", "TMUX": "/tmp/tmux-501/default,1,0"}, icons.Emoji),
	Entry("screen inside Ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "STY": "1234.pts-0", "TERM": "screen-256color"}, icons.Emoji),
	Entry("Zellij inside WezTerm", map[string]string{"TERM_PROGRAM": "WezTerm", "ZELLIJ": "0"}, icons.Emoji),
	Entry("ssh from Ghostty, which carries only TERM", map[string]string{"TERM": "xterm-ghostty"}, icons.Emoji),
	Entry("an empty environment", map[string]string{}, icons.Emoji),
)

var _ = DescribeTable("a set's name",
	func(s icons.Set, name string) {
		Expect(s.String()).To(Equal(name))

		parsed, ok := icons.ParseSet(name)
		Expect(ok).To(BeTrue())
		Expect(parsed).To(Equal(s))
	},
	Entry("glyphs", icons.Glyphs, "glyphs"),
	Entry("emoji", icons.Emoji, "emoji"),
)

var _ = DescribeTable("ParseSet refuses a name that is no set's",
	func(name string) {
		_, ok := icons.ParseSet(name)
		Expect(ok).To(BeFalse())
	},
	Entry("empty", ""),
	Entry("capitalised", "Glyphs"),
	Entry("unknown", "sparkly"),
)
