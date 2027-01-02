package profile

import (
	"fmt"
	"maps"
	"strings"

	"github.com/svanichkin/yggsync/folder"
)

func GeneralRules(overrides folder.Rules) folder.Rules {
	r := folder.Rules{"default": "ask", "text": "merge", "image": "both", "video": "both", "audio": "both", "archive": "both", "document": "ask"}
	maps.Copy(r, overrides)
	return r
}
func (s Share) LocalRules() folder.Rules {
	if s.Policy == "auto" || s.Policy == "" {
		return s.Rules
	}
	r := folder.Rules{"default": s.Policy}
	maps.Copy(r, s.Rules)
	return r
}
func (c *Config) editRule(args []string) error {
	if len(args) != 3 {
		return UsageError("rule")
	}
	scope, key, action := args[0], strings.ToLower(strings.TrimSpace(args[1])), args[2]
	var s Share
	rules := c.Rules
	if scope != "@" {
		var ok bool
		s, ok = c.Shares[scope]
		if !ok {
			return fmt.Errorf("unknown folder %q", scope)
		}
		rules = s.LocalRules()
	}
	if err := (folder.Rules{key: "ask"}).Validate(); err != nil {
		return err
	}
	rules = maps.Clone(rules)
	if action == "reset" {
		delete(rules, key)
	} else {
		if rules == nil {
			rules = folder.Rules{}
		}
		rules[key] = action
	}
	if err := rules.Validate(); err != nil {
		return err
	}
	if scope == "@" {
		c.Rules = rules
	} else {
		s.Policy = "auto"
		s.Rules = rules
		c.Shares[scope] = s
	}
	return nil
}
