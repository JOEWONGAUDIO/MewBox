package subscription

import (
	"regexp"
	"strings"
	"unicode"
)

// Match complete messages only. Providers sometimes duplicate a real node's
// endpoint and credentials to display a notice, so never deduplicate by address.
var providerNotice = regexp.MustCompile(`^(?:` +
	`(?:大量|多数|部分)?节点超时请(?:尝试)?更新订阅|` +
	`更新(?:订阅)?需要在官网激活订阅|请(?:先)?在官网激活订阅|` +
	`禁止使用订阅托管(?:/|或)?转换|` +
	`(?:剩余流量|流量剩余|套餐剩余|trafficremaining|remainingtraffic)[:：]?(?:[0-9]+(?:\.[0-9]+)?(?:[kmgtp]i?b?|b)|不限|无限)|` +
	`(?:套餐到期|订阅到期|到期时间|过期时间|expires?on|expiredate)[:：]?(?:[0-9]{4}[-/.年][0-9]{1,2}[-/.月][0-9]{1,2}日?(?:[0-9]{1,2}:[0-9]{2}(?::[0-9]{2})?)?|长期有效|永久有效|不限)|` +
	`(?:距离下次重置剩余|距离流量重置|流量重置剩余)[:：]?[0-9]+天` +
	`)$`)

// IsProviderNotice also applies to profiles cached by earlier releases.
func IsProviderNotice(name string) bool {
	if name == "" || len(name) > 256 {
		return false
	}
	label := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.Is(unicode.So, r) || strings.ContainsRune("「」『』【】[]“”\"！!。\ufe0f", r) {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
	return providerNotice.MatchString(label)
}
