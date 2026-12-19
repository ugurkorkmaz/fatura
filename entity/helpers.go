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

// ValidationIssue, bir doğrulama hatasının hangi alanda ve neden oluştuğunu
// taşır. Yol alanı ör. "lineItems.0.vatRate" biçimindedir.
type ValidationIssue struct {
	Path    string
	Message string
}

// ValidationError, portala istek gönderilmeden önce yakalanan doğrulama
// hatalarını taşır. Tüm sorunlar tek seferde toplanır.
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

// IsValidTaxOrIdentityNumber, VKN (10 hane) veya TCKN (11 hane) biçimini
// kontrol eder. Yalnızca rakamlardan oluşmalıdır; boşluk kırpılmaz.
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

// ToMinor, lira cinsinden bir değeri tam sayı kuruşa çevirir. Kayan nokta
// artığı (ör. 0.615*100) ondalık 15 anlamlı basamağa temizlenir ve yarım
// değerler sıfırdan uzağa yuvarlanır.
func ToMinor(value float64) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, singleIssueError("Geçersiz tutar", "tutar", "Tutar sonlu bir sayı olmalı.")
	}
	scaled := clearPrecision(value * 100)
	return int64(math.Round(scaled)), nil
}

func clearPrecision(value float64) float64 {
	literal := strconv.FormatFloat(value, 'g', 15, 64)
	parsed, err := strconv.ParseFloat(literal, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return value
	}
	return parsed
}

// FromMinor, kuruş değerini lira cinsine çevirir.
func FromMinor(minor int64) float64 {
	return float64(minor) / 100
}

// FormatMinor, kuruş değerini portalın beklediği iki ondalıklı, nokta
// ayırıcılı metne çevirir (ör. "120.00").
func FormatMinor(minor int64) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	major := minor / 100
	remainder := minor % 100
	return fmt.Sprintf("%s%d.%02d", sign, major, remainder)
}

// FormatAmount, lira cinsinden değeri iki ondalıklı metne çevirir.
func FormatAmount(value float64) (string, error) {
	minor, err := ToMinor(value)
	if err != nil {
		return "", err
	}
	return FormatMinor(minor), nil
}

// ApplyPercent, tam sayı kuruş tutarının yüzdesini kuruş olarak döner.
// Yüzde 0–100 arasında olmalıdır; yarım kuruş sıfırdan uzağa yuvarlanır.
func ApplyPercent(minor int64, percent float64) (int64, error) {
	if math.IsNaN(percent) || math.IsInf(percent, 0) {
		return 0, singleIssueError("Geçersiz oran", "oran", "Oran sonlu bir sayı olmalı.")
	}
	if percent < 0 || percent > 100 {
		return 0, singleIssueError("Geçersiz oran", "oran", "Oran 0 ile 100 arasında olmalı.")
	}
	value := clearPrecision((float64(minor) * percent) / 100)
	return int64(math.Round(value)), nil
}

// SumMinor, kuruş değerlerini toplar.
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

// FormatPortalDate, boş verilmişse bugünün tarihini, aksi halde dd/MM/yyyy,
// dd-MM-yyyy veya yyyy-MM-dd biçimindeki tarihi dd/MM/yyyy olarak döner.
func FormatPortalDate(input string) (string, error) {
	if input == "" {
		return time.Now().Format("02/01/2006"), nil
	}
	if len(input) == 10 && input[2] == '/' && input[5] == '/' {
		parsed, err := time.Parse("02/01/2006", input)
		if err == nil && parsed.Format("02/01/2006") == input {
			return input, nil
		}
		return "", singleIssueError("Geçersiz takvim tarihi", "date", "Takvimde bulunmayan tarih: "+input)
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
	return "", singleIssueError("Tarih biçimi tanınmadı", "date", "Tarih biçimi tanınmadı: "+input)
}

// FormatPortalTime, boş verilmişse şu anki saati, aksi halde HH:mm:ss
// biçimindeki saati doğrulayıp döner.
func FormatPortalTime(input string) (string, error) {
	if input == "" {
		return time.Now().Format("15:04:05"), nil
	}
	if len(input) != 8 || input[2] != ':' || input[5] != ':' {
		return "", singleIssueError("Saat biçimi tanınmadı", "time", "Beklenen biçim: HH:mm:ss")
	}
	for i, ch := range input {
		if i == 2 || i == 5 {
			continue
		}
		if ch < '0' || ch > '9' {
			return "", singleIssueError("Saat biçimi tanınmadı", "time", "Beklenen biçim: HH:mm:ss")
		}
	}
	hour, _ := strconv.Atoi(input[0:2])
	minute, _ := strconv.Atoi(input[3:5])
	second, _ := strconv.Atoi(input[6:8])
	if hour > 23 || minute > 59 || second > 59 {
		return "", singleIssueError("Saat biçimi tanınmadı", "time", "Beklenen biçim: HH:mm:ss")
	}
	return input, nil
}

// NormalizeSummaryDate, portaldan okunan tarihi dd/MM/yyyy biçimine çevirir.
// Ayrıştırılamayan bir metin gelirse ham metni döner; hiç alan gelmezse
// bugünün tarihine düşer.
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

// FormatPortalDateStrict, boş metin dahil tüm girdilerde katı doğrulama
// yapar; okuma yolunda tek bozuk alan hata üretmesin diye çağıran hatayı yutar.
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

// portalString, JS'deki str() davranışını uygular: yalnızca string ve sayı
// kabul edilir; diğer tiplerde ok=false döner.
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
