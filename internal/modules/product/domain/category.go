package domain

import "github.com/google/uuid"

// MaxCategoryDepth is the deepest category level: Gula > Gula Semut > grade.
const MaxCategoryDepth = 3

// CategoryLineage returns the chain from the root down to the category id.
// A missing parent ends the chain, and a cycle is never followed twice.
func CategoryLineage(items []ProductCategory, id uuid.UUID) []ProductCategory {
	byID := make(map[uuid.UUID]ProductCategory, len(items))
	for _, c := range items {
		byID[c.ID] = c
	}
	var chain []ProductCategory
	seen := map[uuid.UUID]bool{}
	for {
		c, ok := byID[id]
		if !ok || seen[id] {
			return chain
		}
		seen[id] = true
		chain = append([]ProductCategory{c}, chain...)
		if c.ParentID == nil {
			return chain
		}
		id = *c.ParentID
	}
}

// CategoryHeight counts the levels of the subtree starting at id (1 for a leaf).
func CategoryHeight(items []ProductCategory, id uuid.UUID) int {
	height := 1
	for _, c := range items {
		lineage := CategoryLineage(items, c.ID)
		for i, a := range lineage {
			if a.ID == id && len(lineage)-i > height {
				height = len(lineage) - i
			}
		}
	}
	return height
}
