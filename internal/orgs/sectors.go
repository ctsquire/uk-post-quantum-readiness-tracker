package orgs

// Sector defines the scope shared by the register and the public directory.
// Only assessed sectors can enter the measurement inventory.
type Sector struct {
	ID, Name, Scope string
	Assessed        bool
}

// Sectors returns the public catalogue in display order.
func Sectors() []Sector {
	return []Sector{
		{SectorBanks, "Banks and building societies", "Banks and building societies in the reviewed PRA register.", true},
		{SectorCentralGov, "Central government departments", "Departments listed in the GOV.UK organisations directory.", true},
		{SectorNHSTrusts, "NHS trusts", "English NHS trusts and foundation trusts listed by the Organisation Data Service.", true},
		{"commodity-trading", "Energy and commodity trading", "UK companies trading energy, metals or other commodities.", false},
		{"energy-utilities", "Energy and utilities", "UK energy and water suppliers and network operators.", false},
		{"telecommunications", "Telecommunications", "UK providers of fixed or mobile communications.", false},
		{"insurance", "Insurance", "UK insurers authorised by the Prudential Regulation Authority.", false},
		{"retail", "Retail", "Retailers selling goods directly to UK consumers.", false},
		{"transport", "Transport", "UK passenger and freight operators and transport infrastructure providers.", false},
		{"technology", "Technology", "UK software, cloud and digital infrastructure providers.", false},
		{"pharmaceuticals", "Pharmaceuticals", "UK developers and manufacturers of medicines.", false},
		{"manufacturing", "Manufacturing", "UK producers of industrial and consumer goods outside pharmaceuticals.", false},
		{"education", "Education", "Registered higher education providers, with separate registers for each UK nation.", false},
		{"professional-services", "Professional services", "UK law, accountancy and consulting firms.", false},
		{"local-government", "Local government", "UK local authorities. The 36 English metropolitan district councils are hand-reviewed; other councils are enrolled automatically from Planning Data and Wikidata identifier records.", false},
	}
}

func assessedSector(id string) bool {
	for _, sector := range Sectors() {
		if sector.ID == id {
			return sector.Assessed
		}
	}
	return false
}
