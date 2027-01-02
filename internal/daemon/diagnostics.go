package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/svanichkin/ysync/internal/engine"
)

func ReadDiagnostics(home string, on bool) *engine.Diagnostics {
	if !on {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(home, "daemon.peers"))
	var d engine.Diagnostics
	if err != nil || json.Unmarshal(b, &d) != nil || d.Peers < 0 {
		return nil
	}
	return &d
}
