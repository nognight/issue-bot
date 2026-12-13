package core

import "testing"

func TestParseCommand(t *testing.T) {
	tests := []struct {
		body string
		want Command
	}{
		{"@ai-bot plan", Plan},
		{" @AI-BOT Analyze\r\nDetails", Analyze},
		{"    @ai-bot plan", ""},
		{"\t@ai-bot plan", ""},
		{"> @ai-bot plan", ""},
		{"Example:\n@ai-bot plan", ""},
		{"```\n@ai-bot plan\n```", ""},
		{"@ai-bot\rplan", ""},
		{"\r@ai-bot plan", ""},
		{"@ai-bot", ""},
		{"@ai-bot implement", ""},
	}
	for _, test := range tests {
		command, ok := ParseCommand(test.body, "@ai-bot")
		if command != test.want || ok != (test.want != "") {
			t.Errorf("ParseCommand(%q) = %q, %t, want %q", test.body, command, ok, test.want)
		}
	}
}
