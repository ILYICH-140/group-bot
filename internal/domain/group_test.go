package domain

import "testing"

func TestGroupHasTopic(t *testing.T) {
	cases := []struct {
		name string
		g    Group
		want bool
	}{
		{"both set", Group{ChatID: 1, TopicID: 2}, true},
		{"no topic", Group{ChatID: 1, TopicID: 0}, false},
		{"no chat", Group{ChatID: 0, TopicID: 2}, false},
		{"empty", Group{}, false},
	}
	for _, c := range cases {
		if got := c.g.HasTopic(); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
