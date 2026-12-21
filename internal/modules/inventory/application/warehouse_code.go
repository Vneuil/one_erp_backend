package application

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var warehouseCodeRe = regexp.MustCompile(`^WH-(\d{2,})$`)

// nextWarehouseSeq returns the highest WH-NN sequence among codes plus one.
func nextWarehouseSeq(existing []string) int {
	max := 0
	for _, c := range existing {
		m := warehouseCodeRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(c)))
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && n > max {
			max = n
		}
	}
	return max + 1
}

func formatWarehouseCode(seq int) string { return fmt.Sprintf("WH-%02d", seq) }
