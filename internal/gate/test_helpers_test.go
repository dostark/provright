package gate

import "slices"

const (
	filePerm = 0o644
	dirPerm  = 0o755
)

func checkIDs(problems []problem) []checkID {
	ids := make([]checkID, 0, len(problems))
	for _, p := range problems {
		ids = append(ids, p.check)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}
