package runstate

import (
	"fmt"
	"os"
	"strings"
)

// ProcessStart returns field 22 of /proc/<pid>/stat, the start time of the
// process, or an empty text when the system does not have it.
func ProcessStart(pid int) string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	// The name in field 2 can have spaces and parentheses, so read past the last ')'.
	_, after, ok := strings.CutLast(string(data), ")")
	if !ok {
		return ""
	}
	fields := strings.Fields(after)
	// The remaining fields start at field 3, so field 22 is index 19.
	if len(fields) <= 19 {
		return ""
	}
	return fields[19]
}
