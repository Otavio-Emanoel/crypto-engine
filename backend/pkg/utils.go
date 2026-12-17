package pkg

import "strconv"

// ParseFloat64 converts a numeric string to float64, returning 0 on parse error.
func ParseFloat64(value string) float64 {
	result, _ := strconv.ParseFloat(value, 64)
	return result
}
