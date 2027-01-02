//go:build !windows

package daemon

import "github.com/svanichkin/ysync/internal/profile"

func ServiceCommand(home, action string) error {
	return profile.UsageError("service")
}
