package routing

import "testing"

func TestMatch(t *testing.T) {
 rules := []string{"chatgpt.com", "*.openai.com"}
 for _, c := range []struct{ host string; want bool }{
 {"CHATGPT.COM.",true},{"api.openai.com",true},{"openai.com",false},{"evilopenai.com",false},{"api.openai.com.evil.net",false},{"",false},
 } {
 if got := Match(c.host,rules); got != c.want { t.Errorf("Match(%q) = %v, want %v",c.host,got,c.want) }
 }
}
