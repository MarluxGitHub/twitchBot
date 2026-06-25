package service

import "testing"

func TestInterpolate(t *testing.T) {
	vars := map[string]string{
		"user":    "Alice",
		"touser":  "Bob",
		"channel": "marlux",
	}
	resolve := func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}

	cases := []struct {
		in, want string
	}{
		{"hello $user!", "hello Alice!"},
		{"@$touser welcome to $channel", "@Bob welcome to marlux"},
		{"no vars here", "no vars here"},
		{"$unknown stays", "$unknown stays"},
		{"price is $$5", "price is $5"},
		{"trailing $", "trailing $"},
		{"$user$user", "AliceAlice"},
	}
	for _, c := range cases {
		if got := interpolate(c.in, resolve); got != c.want {
			t.Errorf("interpolate(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
