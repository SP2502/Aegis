package policy

const (
	CategoryAdult uint16 = 1 << iota
	CategoryGambling
	CategoryMalware
	CategoryPhishing
	KnownCategoryMask = CategoryAdult | CategoryGambling | CategoryMalware | CategoryPhishing
)

type CategorySettings struct {
	Adult    bool `json:"adult_enabled"`
	Gambling bool `json:"gambling_enabled"`
	Malware  bool `json:"malware_enabled"`
	Phishing bool `json:"phishing_enabled"`
}

func (c CategorySettings) Mask() uint16 {
	var m uint16
	if c.Adult {
		m |= CategoryAdult
	}
	if c.Gambling {
		m |= CategoryGambling
	}
	if c.Malware {
		m |= CategoryMalware
	}
	if c.Phishing {
		m |= CategoryPhishing
	}
	return m
}

// CategorySource is an immutable-reader boundary; lookups never perform I/O.
// The source must return category mask and version from the same snapshot.
type CategorySource interface{ LookupNormalized(string) (uint16, uint64) }
