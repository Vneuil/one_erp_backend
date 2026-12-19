package application

// CreateCompanyDTO holds input data for creating a new company
type CreateCompanyDTO struct {
	Code                 string  `json:"code"`
	Name                 string  `json:"name"`
	Email                string  `json:"email"`
	Phone                string  `json:"phone"`
	Fax                  string  `json:"fax"`
	Address              string  `json:"address"`
	City                 string  `json:"city"`
	Province             string  `json:"province"`
	Country              string  `json:"country"`
	PostalCode           string  `json:"postalCode"`
	TaxID                string  `json:"taxId"`
	CertificationCodes   string  `json:"certificationCodes"`
	Currency             string  `json:"currency"`
	SignerName           string  `json:"signerName"`
	SignerTitle          string  `json:"signerTitle"`
	DefaultBankAccountID *string `json:"defaultBankAccountId,omitempty"`
	DefaultInvoiceNote   string  `json:"defaultInvoiceNote"`
}

// UpdateCompanyDTO holds input data for updating an existing company
type UpdateCompanyDTO struct {
	Name                 *string `json:"name"`
	Email                *string `json:"email"`
	Phone                *string `json:"phone"`
	Fax                  *string `json:"fax"`
	Address              *string `json:"address"`
	City                 *string `json:"city"`
	Province             *string `json:"province"`
	Country              *string `json:"country"`
	PostalCode           *string `json:"postalCode"`
	TaxID                *string `json:"taxId"`
	CertificationCodes   *string `json:"certificationCodes"`
	Currency             *string `json:"currency"`
	SignerName           *string `json:"signerName"`
	SignerTitle          *string `json:"signerTitle"`
	DefaultBankAccountID *string `json:"defaultBankAccountId"`
	DefaultInvoiceNote   *string `json:"defaultInvoiceNote"`
	IsActive             *bool   `json:"isActive"`
}
