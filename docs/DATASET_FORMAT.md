# Dataset format1 / normalization1

This layout was read from supplied `pkg/dataset`; all integers are little endian.
The client uses that reader, not a second format implementation.

| Header byte range | Meaning |
|---|---|
| 0..7 | AEGISDB followed by NUL |
| 8..9 | uint16 format version1 |
| 10..11 | uint16 normalization version1 |
| 12..15 | uint32 domain count |
| 16..19 | uint32 category JSON byte count |
| 20..23 | uint32 domain blob byte count |
| 24..55 | SHA-256 of all bytes after the64-byte header |
| 56..63 | Zero reserved bytes |

Category JSON is exactly the canonical four `{id,bit}` entries: adult1, gambling2,
malware4, phishing8, in that order. The index has count×10 bytes: offset uint32,
length uint16, exact_mask uint16, subdomain_mask uint16. The normalized ASCII domain
blob follows it. Records are strictly sorted, contiguous, unique, fully bounded and
carry only known nonzero category masks. Payload hash alone does not authenticate data;
the signed manifest binds compressed and raw hashes, versions, sizes and count.

Lookup of the base returns Exact|Subdomains. Lookup of children returns the ancestor's
Subdomains mask only, unioned with other applicable records. Boundary matching excludes
notexample.test and example.test.attacker.test. Zero means unclassified, never safe.
Core normalization compatibility is checked against the supplied domain vectors; the
existing DNS service-name/root handling remains separate from strict domain rule input.
