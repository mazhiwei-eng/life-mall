package regex_utils

import (
	"life-mall/internal/base/regex_patterns"
	"regexp"
)

var phoneRegexp = regexp.MustCompile(regex_patterns.PhoneRegex)

func IsPhoneInvalid(phone string) bool {
	return !phoneRegexp.MatchString(phone)
}
