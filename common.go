package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"math"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const Version = "1.1.0"

type M = map[string]any
type publicError struct {
	status  int
	message string
}

func (e *publicError) Error() string { return e.message }
func E(code int, msg string) error   { return &publicError{code, msg} }
func Status(err error) int {
	if err == nil {
		return 200
	}
	var pe *publicError
	if errors.As(err, &pe) {
		return pe.status
	}
	return 500
}
func Message(err error) string {
	if err == nil {
		return ""
	}
	var pe *publicError
	if errors.As(err, &pe) {
		return pe.message
	}
	return "本机服务暂时不可用，请检查程序和存储状态"
}
func S(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	case bool, int, int32, int64, uint, uint64, float32:
		return fmt.Sprint(v)
	}
	return ""
}
func Num(v any) float64 {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	default:
		n, _ = strconv.ParseFloat(strings.TrimSpace(S(v)), 64)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}
func I64(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return int64(Num(v))
}
func Int(v any) int { return int(I64(v)) }
func B(v any) bool  { b, _ := v.(bool); return b }
func Obj(v any) M   { m, _ := v.(M); return m }
func Maps(v any) []M {
	if m, ok := v.([]M); ok {
		return m
	}
	a := []M{}
	for _, item := range List(v) {
		if m := Obj(item); m != nil {
			a = append(a, m)
		}
	}
	return a
}
func List(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []M:
		a := make([]any, len(s))
		for i, x := range s {
			a[i] = x
		}
		return a
	case []string:
		a := make([]any, len(s))
		for i, x := range s {
			a[i] = x
		}
		return a
	case []int:
		a := make([]any, len(s))
		for i, x := range s {
			a[i] = x
		}
		return a
	}
	return []any{}
}
func Texts(v any) []string {
	if x, ok := v.([]string); ok {
		return x
	}
	out := []string{}
	for _, item := range List(v) {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
func Clean(v any, n int) string {
	if n <= 0 {
		return ""
	}
	s := strings.Join(strings.FieldsFunc(S(v), func(c rune) bool { return unicode.IsControl(c) || unicode.IsSpace(c) }), " ")
	if len(s) <= n {
		return s
	}
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
func Clone(m M) M {
	if m == nil {
		return nil
	}
	out := make(M, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}
func cloneValue(v any) any {
	switch x := v.(type) {
	case M:
		return Clone(x)
	case []M:
		out := make([]M, len(x))
		for i, m := range x {
			out[i] = Clone(m)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, z := range x {
			out[i] = cloneValue(z)
		}
		return out
	case []string:
		return append([]string{}, x...)
	case []int:
		return append([]int{}, x...)
	}
	return v
}
func Ms() int64 { return time.Now().UnixMilli() }

var chinaClock = time.FixedZone("UTC+8", 8*3600)

func Day(ms int64) string   { return time.UnixMilli(ms).In(chinaClock).Format(time.DateOnly) }
func Clock(ms int64) string { return time.UnixMilli(ms).In(chinaClock).Format("2006-01-02 15:04") }
func Hash(s string) string  { sum := sha256.Sum256([]byte(s)); return hex.EncodeToString(sum[:]) }
func ID() string            { return uuid.NewString() }
func Token(prefix string) string {
	buf := make([]byte, 32)
	_, _ = rand.Read(buf)
	return prefix + "_" + base64.RawURLEncoding.EncodeToString(buf)
}
func Equal(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(Hash(a)), []byte(Hash(b))) == 1
}
func newPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(90000000))
	if err != nil {
		panic(err)
	}
	return strconv.Itoa(int(n.Int64()) + 10000000)
}
func SafeURL(s string) string {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(s) > 2000 || strings.Contains(s, "\\") {
		return ""
	}
	return u.String()
}
func Endpoint(s string) (string, error) {
	s = strings.TrimSpace(s)
	u, e := url.Parse(s)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || len(s) > 400 || strings.ContainsAny(s, "#?\\") {
		return "", E(400, "请填写不含账号、查询串或片段的有效服务地址")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopbackHost(u.Hostname())) {
		return "", E(400, "服务地址必须使用 HTTPS，本机回环地址可用 HTTP")
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}
func isLoopbackHost(s string) bool {
	return s == "127.0.0.1" || s == "::1" || strings.EqualFold(s, "localhost")
}

var secretWords = regexp.MustCompile(`(?i)(?:sk-|(?:sj[capxm]|bha|xj\w?)_)[\w.-]{8,}|Bearer\s+\S+`)
var phoneNumbers = regexp.MustCompile(`(?:\+?86[ -]?)?1[3-9](?:[ -]?\d){9}`)
var emailAddresses = regexp.MustCompile(`(?i)[\w.+-]+@[\w.-]+\.[a-z]{2,}`)

func Redact(v any, n int) string {
	s := secretWords.ReplaceAllString(Clean(v, n*2), "[密钥]")
	s = phoneNumbers.ReplaceAllString(s, "[电话]")
	return Clean(emailAddresses.ReplaceAllString(s, "[邮箱]"), n)
}
func Field(v any, label string, n int) (string, error) {
	s, ok := v.(string)
	s = strings.TrimSpace(s)
	if !ok || Clean(s, n) == "" || utf8.RuneCountInString(s) > n {
		return "", E(400, fmt.Sprintf("%s应填写 1 至 %d 个字符", label, n))
	}
	return Clean(s, n), nil
}
func CheckSecret(s string) error {
	if len(s) > 0 && len(s) <= 2048 && strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) < 0 {
		return nil
	}
	return E(400, "密钥格式无效，不能含空格和换行")
}
