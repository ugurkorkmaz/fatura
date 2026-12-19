package entity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// ValidationIssue describes which field a validation error occurred in and
// why. The Path field has a form such as "lineItems.0.vatRate".
type ValidationIssue struct {
	Path    string
	Message string
}

// ValidationError holds validation errors caught before sending a request to
// the portal. All issues are collected at once.
type ValidationError struct {
	Message string
	Issues  []ValidationIssue
}

func (e *ValidationError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return e.Message
}

func newValidationError(prefix string, issues []ValidationIssue) *ValidationError {
	parts := make([]string, 0, len(issues))
	for _, issue := range issues {
		parts = append(parts, issue.Message)
	}
	message := prefix
	if len(parts) > 0 {
		message = prefix + ": " + strings.Join(parts, " | ")
	}
	return &ValidationError{Message: message, Issues: issues}
}

func singleIssueError(prefix, path, message string) *ValidationError {
	return newValidationError(prefix, []ValidationIssue{{Path: path, Message: message}})
}

// IsValidUUID reports whether value is a canonical 36-character UUID string
// in 8-4-4-4-12 form with hexadecimal digits.
func IsValidUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		switch i {
		case 8, 13, 18, 23:
			if value[i] != '-' {
				return false
			}
		default:
			ch := value[i]
			if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
				return false
			}
		}
	}
	return true
}

// IsValidTaxOrIdentityNumber checks the format of a VKN (10 digits) or TCKN
// (11 digits). It must consist of digits only; whitespace is not trimmed.
func IsValidTaxOrIdentityNumber(value string) bool {
	if len(value) != 10 && len(value) != 11 {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

// ToMinor converts a value in lira to integer kuruş. Floating point residue
// (e.g. 0.615*100) is cleaned to 15 significant decimal digits, and half
// values are rounded away from zero. Values that cannot be represented as an
// int64 kuruş amount are rejected instead of overflowing.
func ToMinor(value float64) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, singleIssueError("Invalid amount", "amount", "Amount must be a finite number.")
	}
	scaled := clearPrecision(value * 100)
	if !isFinite(scaled) || scaled >= float64(math.MaxInt64) || scaled <= float64(math.MinInt64) {
		return 0, singleIssueError("Invalid amount", "amount", "Amount is too large.")
	}
	rounded := math.Round(scaled)
	if rounded >= float64(math.MaxInt64) || rounded <= float64(math.MinInt64) {
		return 0, singleIssueError("Invalid amount", "amount", "Amount is too large.")
	}
	return int64(rounded), nil
}

func clearPrecision(value float64) float64 {
	literal := strconv.FormatFloat(value, 'g', 15, 64)
	parsed, err := strconv.ParseFloat(literal, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return value
	}
	return parsed
}

// FromMinor converts a kuruş value to lira.
func FromMinor(minor int64) float64 {
	return float64(minor) / 100
}

// FormatMinor converts a kuruş value to the two-decimal, dot-separated text
// expected by the portal (e.g. "120.00").
func FormatMinor(minor int64) string {
	sign := ""
	var magnitude uint64
	if minor < 0 {
		sign = "-"
		magnitude = uint64(-(minor + 1)) + 1
	} else {
		magnitude = uint64(minor)
	}
	major := magnitude / 100
	remainder := magnitude % 100
	return fmt.Sprintf("%s%d.%02d", sign, major, remainder)
}

// FormatAmount converts a value in lira to two-decimal text.
func FormatAmount(value float64) (string, error) {
	minor, err := ToMinor(value)
	if err != nil {
		return "", err
	}
	return FormatMinor(minor), nil
}

// ApplyPercent returns the percentage of an integer kuruş amount as kuruş.
// The percentage must be between 0 and 100; half kuruş rounds away from zero.
func ApplyPercent(minor int64, percent float64) (int64, error) {
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return 0, singleIssueError("Invalid rate", "rate", "Rate must be a finite number.")
	}
	if percent < 0 || percent > 100 {
		return 0, singleIssueError("Invalid rate", "rate", "Rate must be between 0 and 100.")
	}
	if percent == 0 || minor == 0 {
		return 0, nil
	}
	if percent == 100 {
		return minor, nil
	}
	value := clearPrecision((float64(minor) * percent) / 100)
	if !isFinite(value) || value >= float64(math.MaxInt64) || value <= float64(math.MinInt64) {
		return 0, singleIssueError("Invalid rate", "rate", "Percentage result is too large.")
	}
	rounded := math.Round(value)
	if rounded >= float64(math.MaxInt64) || rounded <= float64(math.MinInt64) {
		return 0, singleIssueError("Invalid rate", "rate", "Percentage result is too large.")
	}
	return int64(rounded), nil
}

// SumMinor sums kuruş values.
func SumMinor(values []int64) int64 {
	var total int64
	for _, value := range values {
		total += value
	}
	return total
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

var (
	portalDateLayouts = []string{"02/01/2006", "02-01-2006", "2006-01-02"}
)

// FormatPortalDate returns today's date if the input is empty; otherwise it
// returns a date in dd/MM/yyyy, dd-MM-yyyy, or yyyy-MM-dd format as dd/MM/yyyy.
func FormatPortalDate(input string) (string, error) {
	if input == "" {
		return time.Now().Format("02/01/2006"), nil
	}
	if len(input) == 10 && input[2] == '/' && input[5] == '/' {
		parsed, err := time.Parse("02/01/2006", input)
		if err == nil && parsed.Format("02/01/2006") == input {
			return input, nil
		}
		return "", singleIssueError("Invalid calendar date", "date", "Date does not exist in the calendar: "+input)
	}
	for _, layout := range portalDateLayouts[1:] {
		text := input
		if layout == "2006-01-02" && len(text) > 10 {
			text = text[:10]
		}
		parsed, err := time.Parse(layout, text)
		if err == nil && parsed.Format(layout) == text {
			return parsed.Format("02/01/2006"), nil
		}
	}
	return "", singleIssueError("Unrecognized date format", "date", "Unrecognized date format: "+input)
}

// FormatPortalTime returns the current time if the input is empty; otherwise
// it validates and returns the time in HH:mm:ss format.
func FormatPortalTime(input string) (string, error) {
	if input == "" {
		return time.Now().Format("15:04:05"), nil
	}
	if len(input) != 8 || input[2] != ':' || input[5] != ':' {
		return "", singleIssueError("Unrecognized time format", "time", "Expected format: HH:mm:ss")
	}
	for i, ch := range input {
		if i == 2 || i == 5 {
			continue
		}
		if ch < '0' || ch > '9' {
			return "", singleIssueError("Unrecognized time format", "time", "Expected format: HH:mm:ss")
		}
	}
	hour, _ := strconv.Atoi(input[0:2])
	minute, _ := strconv.Atoi(input[3:5])
	second, _ := strconv.Atoi(input[6:8])
	if hour > 23 || minute > 59 || second > 59 {
		return "", singleIssueError("Unrecognized time format", "time", "Expected format: HH:mm:ss")
	}
	return input, nil
}

// NormalizeSummaryDate converts a date read from the portal to dd/MM/yyyy
// format. If unparseable text arrives, it returns the raw text; if the field
// is absent, it falls back to today's date.
func NormalizeSummaryDate(raw any) string {
	if raw == nil {
		return time.Now().Format("02/01/2006")
	}
	text, ok := portalString(raw)
	if !ok {
		return time.Now().Format("02/01/2006")
	}
	formatted, err := FormatPortalDateStrict(text)
	if err != nil {
		return text
	}
	return formatted
}

// FormatPortalDateStrict performs strict validation on all inputs, including
// empty text; the caller swallows the error so a single malformed field does
// not cause an error on the read path.
func FormatPortalDateStrict(input string) (string, error) {
	if input == "" {
		return "", errors.New("empty date")
	}
	return FormatPortalDate(input)
}

func normalizeSummaryDateRaw(raw map[string]any, key string) string {
	value, ok := raw[key]
	if !ok {
		return time.Now().Format("02/01/2006")
	}
	return NormalizeSummaryDate(value)
}

// portalString mimics JS str() behavior: only strings and numbers are
// accepted; other types return ok=false.
func portalString(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, true
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return strconv.FormatInt(i, 10), true
		}
		if f, err := v.Float64(); err == nil {
			return formatJSFloat(f), true
		}
		return v.String(), true
	case float64:
		return formatJSFloat(v), true
	case float32:
		return formatJSFloat(float64(v)), true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int32:
		return strconv.FormatInt(int64(v), 10), true
	case uint64:
		return strconv.FormatUint(v, 10), true
	case uint:
		return strconv.FormatUint(uint64(v), 10), true
	case bool:
		return "", false
	default:
		return "", false
	}
}

func formatJSFloat(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "0"
	}
	if value == math.Trunc(value) && math.Abs(value) < 1e15 {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func strField(raw map[string]any, key, fallback string) string {
	value, ok := raw[key]
	if !ok {
		return fallback
	}
	if text, ok := portalString(value); ok {
		return text
	}
	return fallback
}

func strValue(value any, fallback string) string {
	if text, ok := portalString(value); ok {
		return text
	}
	return fallback
}

func numValue(value any, fallback float64) float64 {
	switch v := value.(type) {
	case json.Number:
		if f, err := v.Float64(); err == nil && isFinite(f) {
			return f
		}
		return fallback
	case float64:
		if isFinite(v) {
			return v
		}
		return fallback
	case float32:
		f := float64(v)
		if isFinite(f) {
			return f
		}
		return fallback
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case int32:
		return float64(v)
	case uint:
		return float64(v)
	case uint64:
		return float64(v)
	case string:
		trimmed := strings.TrimSpace(v)
		normalized := trimmed
		if strings.Contains(trimmed, ",") {
			normalized = strings.ReplaceAll(trimmed, ".", "")
			normalized = strings.Replace(normalized, ",", ".", 1)
		}
		if normalized == "" {
			return fallback
		}
		f, err := strconv.ParseFloat(normalized, 64)
		if err != nil || !isFinite(f) {
			return fallback
		}
		return f
	default:
		return fallback
	}
}

func numField(raw map[string]any, key string, fallback float64) float64 {
	value, ok := raw[key]
	if !ok {
		return fallback
	}
	return numValue(value, fallback)
}

func asRawMap(value any) map[string]any {
	if m, ok := value.(map[string]any); ok && m != nil {
		return m
	}
	return map[string]any{}
}

func asRawSlice(value any) []any {
	if s, ok := value.([]any); ok {
		return s
	}
	return nil
}

func decodeRawObject(data []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return map[string]any{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var raw map[string]any
	if err := decoder.Decode(&raw); err != nil {
		return nil, err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return raw, nil
}
