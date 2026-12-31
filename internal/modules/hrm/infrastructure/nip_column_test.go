package infrastructure

import (
	"sync"
	"testing"

	"github.com/divinecoid/one-backend/internal/modules/hrm/domain"
	"gorm.io/gorm/schema"
)

// EmployeeNIPExists writes the column name by hand; a wrong one fails every new employee.
func TestEmployeeNIPColumn(t *testing.T) {
	s, err := schema.Parse(&domain.Employee{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.LookUpField("NIP").DBName; got != "n_ip" {
		t.Fatalf("NIP column is %q, update EmployeeNIPExists", got)
	}
}
