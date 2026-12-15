package analyze

import (
	"strconv"
	"strings"
)

// Only explicit numeric schema versions can establish incompatibility.
// Older PDM files can omit the patch or even the minor component.
func pythonLockVersion(version string) (major, minor uint64, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) > 3 {
		return 0, 0, false
	}
	var numbers [3]uint64
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return 0, 0, false
		}
		numbers[i] = n
	}
	return numbers[0], numbers[1], true
}
