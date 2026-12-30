package folder

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Rules maps a file type, an extension pattern (*.md), or "default" to
// merge, ask, both, newest or external[:name]. Use lowercase keys.
type Rules map[string]string

// ConflictRules checks the folder before the general rules. Within each
// scope the longest matching extension wins, then type, then default.
type ConflictRules struct {
	General Rules
	Folder  Rules
}

// Resolver has the same contract as Options.Resolver.
type Resolver func(ctx context.Context, now, earlier string) (string, error)

var extensionPattern = regexp.MustCompile(`^\*\.[a-z0-9_+-]+(\.[a-z0-9_+-]+)*$`)
var externalAction = regexp.MustCompile(`^external(:[a-z][a-z0-9_]{0,31})?$`)

func (r Rules) Validate() error {
	for k, v := range r {
		switch k {
		case "text", "image", "audio", "video", "document", "archive", "other", "default":
		default:
			if !extensionPattern.MatchString(k) {
				return fmt.Errorf("folder: invalid type or extension %q", k)
			}
		}
		switch v {
		case "merge", "ask", "both", "newest":
		default:
			if !externalAction.MatchString(v) {
				return fmt.Errorf("folder: invalid action %q", v)
			}
		}
	}
	return nil
}

func (r Rules) match(name, kind string) string {
	if len(r) == 0 {
		return ""
	}
	for i := 1; i < len(name); i++ {
		if name[i] == '.' {
			if v := r["*"+name[i:]]; v != "" {
				return v
			}
		}
	}
	if v := r[kind]; v != "" {
		return v
	}
	return r["default"]
}

// Action returns ask if neither scope has a matching rule.
func (r ConflictRules) Action(key string) string {
	name := strings.ToLower(path.Base(key))
	kind := FileType(name)
	if v := r.Folder.match(name, kind); v != "" {
		return v
	}
	if v := r.General.match(name, kind); v != "" {
		return v
	}
	return "ask"
}

// Conflict is the fallback if a merge cannot be made.
func (r ConflictRules) Conflict(key string) Conflict {
	switch r.Action(key) {
	case "both":
		return KeepBoth
	case "newest":
		return Newest
	default:
		return Ask
	}
}

// Apply replaces the conflict settings in opts. Resolver keys are the full
// action strings. A missing handler leaves both versions pending.
func (r ConflictRules) Apply(opts Options, handlers map[string]Resolver) (Options, error) {
	if err := r.General.Validate(); err != nil {
		return opts, err
	}
	if err := r.Folder.Validate(); err != nil {
		return opts, err
	}
	r = ConflictRules{General: maps.Clone(r.General), Folder: maps.Clone(r.Folder)}
	opts.Conflict = Ask
	opts.Rule = r.Conflict
	opts.Text = func(key string) bool { return r.Action(key) == "merge" }
	opts.Resolver = nil
	active := map[string]Resolver{}
	for _, rules := range []Rules{r.General, r.Folder} {
		for _, v := range rules {
			if externalAction.MatchString(v) && handlers[v] != nil {
				active[v] = handlers[v]
			}
		}
	}
	if len(active) > 0 {
		opts.Resolver = func(ctx context.Context, now, earlier string) (string, error) {
			fn := active[r.Action(filepath.Base(now))]
			if fn == nil {
				return "", errors.New("folder: pending manual decision")
			}
			return fn(ctx, now, earlier)
		}
	}
	return opts, nil
}
