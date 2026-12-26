package config

import "aegis/internal/jsonutil"

func rejectDuplicateKeys(b []byte) error { return jsonutil.Validate(b) }
