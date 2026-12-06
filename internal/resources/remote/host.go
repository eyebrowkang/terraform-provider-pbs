package remote

import "regexp"

// hostPattern is PBS's pattern for a host: a DNS name, an IPv4 address or an IPv6 address in
// one of the forms of RFC 3986. It's built the way PBS builds it, so that it's the same
// regular expression, character for character.
var hostPattern = regexp.MustCompile(`^(?:` + dnsName + `|(?:` + ipv4 + `|` + ipv6 + `))$`)

const (
	label   = `(?:[a-zA-Z0-9](?:[a-zA-Z0-9\-]*[a-zA-Z0-9])?)`
	dnsName = `(?:(?:` + label + `\.)*` + label + `)`

	octet = `(?:25[0-5]|(?:2[0-4]|1[0-9]|[1-9])?[0-9])`
	ipv4  = `(?:(?:` + octet + `\.){3}` + octet + `)`

	h16  = `(?:[0-9a-fA-F]{1,4})`
	ls32 = `(?:(?:` + ipv4 + `|` + h16 + `:` + h16 + `))`
	ipv6 = `(?:` +
		`(?:(?:(?:` + h16 + `:){6})` + ls32 + `)|` +
		`(?:(?:::(?:` + h16 + `:){5})` + ls32 + `)|` +
		`(?:(?:(?:` + h16 + `)?::(?:` + h16 + `:){4})` + ls32 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,1}` + h16 + `)?::(?:` + h16 + `:){3})` + ls32 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,2}` + h16 + `)?::(?:` + h16 + `:){2})` + ls32 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,3}` + h16 + `)?::(?:` + h16 + `:){1})` + ls32 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,4}` + h16 + `)?::)` + ls32 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,5}` + h16 + `)?::)` + h16 + `)|` +
		`(?:(?:(?:(?:` + h16 + `:){0,6}` + h16 + `)?::))` +
		`)`
)
