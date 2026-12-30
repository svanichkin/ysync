package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/svanichkin/yggsync/folder"
)

func generalRules(overrides folder.Rules) folder.Rules {
	r := folder.Rules{"default": "ask", "text": "merge", "image": "both", "video": "both", "audio": "both", "archive": "both", "document": "ask"}
	maps.Copy(r, overrides)
	return r
}
func (s share) localRules() folder.Rules {
	if s.Policy == "auto" || s.Policy == "" {
		return s.Rules
	}
	r := folder.Rules{"default": s.Policy}
	maps.Copy(r, s.Rules)
	return r
}
func (c *config) editRule(args []string) error {
	if len(args) != 3 {
		return usage("rule")
	}
	scope, key, action := args[0], strings.ToLower(strings.TrimSpace(args[1])), args[2]
	var s share
	rules := c.Rules
	if scope != "@" {
		var ok bool
		s, ok = c.Shares[scope]
		if !ok {
			return fmt.Errorf("unknown folder %q", scope)
		}
		rules = s.localRules()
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

func (m *classic) rulesMenu(scope string, general, local folder.Rules, perFolder *column) *column {
	c := new(column)
	active := local
	if scope == "@" {
		active = generalRules(general)
	}
	handlers := resolverPrograms()
	choicesFor := func(key string, pattern *string) *column {
		choices := new(column)
		value := active[key]
		if value == "" {
			value = "reset"
		}
		if pattern != nil {
			choices.items = append(choices.items, entry{name: "*.md", field: pattern, valid: required})
		}
		option := func(action, label string) {
			choices.add(label, nil, func() {
				selector := key
				if pattern != nil {
					if !m.checkFields(choices) {
						choices.pos = 0
						return
					}
					selector = strings.ToLower(strings.TrimSpace(*pattern))
					if !strings.HasPrefix(selector, "*.") {
						selector = "*." + strings.TrimPrefix(selector, ".")
					}
					if err := (folder.Rules{selector: action}).Validate(); err != nil {
						choices.pos = 0
						m.message(tr("Extension"))
						return
					}
					if _, exists := active[selector]; exists {
						m.message(tr("DuplicateRule"))
						return
					}
				}
				m.execute([]string{"rule", scope, selector, action})
			})
			if pattern == nil && value == action {
				choices.pos = len(choices.items) - 1
				choices.items[choices.pos].indicator(true, nil)
			}
		}
		if pattern == nil {
			if scope != "@" {
				option("reset", tr("Inherit"))
			} else if key == "other" {
				option("reset", tr("Default"))
			}
		}
		if key == "text" || strings.HasPrefix(key, "*.") || pattern != nil || value == "merge" {
			option("merge", tr("Merge"))
		}
		option("ask", tr("Ask"))
		option("both", tr("KeepBoth"))
		option("newest", tr("Newest"))
		if handlers["external"] == "" {
			option("external", tr("ExternalUnknown"))
		} else {
			option("external", tr("External"))
		}
		for _, name := range slices.Sorted(maps.Keys(handlers)) {
			if name != "external" {
				option(name, tr("ExternalNamed")+strings.TrimPrefix(name, "external:"))
			}
		}
		if strings.HasPrefix(value, "external:") && handlers[value] == "" {
			option(value, value+" ?")
		}
		if scope == "@" && strings.HasPrefix(key, "*.") {
			m.navigation(choices, false, deleteItem(func() { m.execute([]string{"rule", scope, key, "reset"}) }))
		} else {
			m.navigation(choices, false)
		}
		return choices
	}
	typeNames := [][2]string{
		{"text", tr("Text")}, {"image", tr("Images")}, {"video", tr("Video")}, {"audio", tr("Audio")},
		{"document", tr("Documents")}, {"archive", tr("Archives")}, {"other", tr("Other")}, {"default", tr("Default")},
	}

	for _, pair := range typeNames {
		c.add(pair[1], choicesFor(pair[0], nil), nil)
	}
	for _, k := range slices.Sorted(maps.Keys(active)) {
		if strings.HasPrefix(k, "*.") {
			c.add(k, choicesFor(k, nil), nil)
		}
	}
	if perFolder != nil && len(perFolder.items) > 0 {
		m.sub(c, tr("ByFolder"), perFolder)
	}
	create := choicesFor("", new(string))
	m.navigation(c, false, entry{name: "+", tone: [3]int{40, 200, 70}, child: create})
	return c
}
