module aegis

go 1.26.0

require (
	github.com/Microsoft/go-winio v0.6.3
	github.com/miekg/dns v1.1.73
	golang.org/x/net v0.61.0
	golang.org/x/sys v0.49.0
)

require golang.org/x/text v0.43.0 // indirect

require aegis-intelligence v0.0.0
replace aegis-intelligence => ./third_party/aegis-intelligence
