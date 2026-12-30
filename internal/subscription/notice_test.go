package subscription

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestProviderNoticeLabels(t *testing.T) {
	for _, name := range []string{
		"大量节点超时请「更新订阅」", "更新需要在官网「激活订阅」", "禁止使用「订阅托管 / 转换」",
		"📢 剩余流量：13.42 GB", "套餐到期:2027-09-01", "距离下次重置剩余：3 天",
		"Remaining traffic: 123.4 GiB", "Expire Date: 2028/12/31",
	} {
		if !IsProviderNotice(name) {
			t.Errorf("missed notice %q", name)
		}
	}
	for _, name := range []string{"香港 01", "美国·大流量", "剩余流量专线", "更新订阅", "官网",
		"Update", "HK 10 GB", "套餐到期：香港", "到期时间 2027-05-05 日本线路", "Traffic Remaining - JP", "新加坡 03 | 激活订阅"} {
		if IsProviderNotice(name) {
			t.Errorf("matched non-notice %q", name)
		}
	}
}

func TestFilterProviderNotices(t *testing.T) {
	yaml := "proxies:\n"
	var links []string
	for _, label := range []string{"大量节点超时请「更新订阅」", "更新需要在官网「激活订阅」", "禁止使用「订阅托管 / 转换」", "HK 01", "HK 02"} {
		yaml += fmt.Sprintf("  - {name: %q, type: trojan, server: peer.example, port: 443, password: demo}\n", label)
		links = append(links, "trojan://demo@peer.example:443#"+url.PathEscape(label))
	}
	yaml += "  - {name: unsupported, type: unknown}\n"
	links = append(links, "unknown://invalid")
	for _, raw := range []string{yaml, strings.Join(links, "\n"), encoded(strings.Join(links, "\n"))} {
		for _, local := range []bool{false, true} {
			result, err := parse([]byte(raw), local)
			if err != nil || result.Notices != 3 || result.Skipped != 1 || len(result.Nodes) != 2 ||
				result.Nodes[0]["name"] != "HK 01" || result.Nodes[1]["name"] != "HK 02" {
				t.Errorf("notice filter mismatch: %d nodes / %d notices / %d skipped (%v)", len(result.Nodes), result.Notices, result.Skipped, err)
			}
		}
	}
	if _, err := Parse([]byte(links[0])); err == nil {
		t.Fatal("a notice-only update must not replace a working profile")
	}
}
