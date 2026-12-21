package routing

import "strings"

// Match accepts exact names and explicit wildcard suffixes.
func Match(host string, rules []string) bool {
 host = strings.ToLower(strings.TrimSuffix(host, "."))
 if host == "" { return false }
 for _, rule := range rules {
  rule = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(rule), "."))
  if strings.HasPrefix(rule, "*.") {
   suffix := rule[1:]
   if len(host) > len(suffix) && strings.HasSuffix(host, suffix) { return true }
  } else if host == rule { return true }
 }
 return false
}
