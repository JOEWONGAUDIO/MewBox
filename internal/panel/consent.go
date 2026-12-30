package panel

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"mewbox/internal/kernel"
)

// Consent is per installation. It gates the management API, leaving any
// pre-existing proxy configuration and startup policy untouched on upgrade.
const consentVersion = 1

// The same notice has one exact phrase per display language. A language
// preference is local to the browser and never part of the consent record.
func acceptedPhrase(phrase string) bool {
	switch phrase {
	case "我知道需要自备节点", "我知道需要自備節點", "I need my own nodes",
		"ノードは自分で用意します", "노드는 직접 준비합니다":
		return true
	}
	return false
}

type consentRecord struct {
	Version int `json:"version"`
}

func hasConsent(dir string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "consent.json"))
	var record consentRecord
	return err == nil && json.Unmarshal(data, &record) == nil && record.Version == consentVersion
}

func (a *auth) accept(w http.ResponseWriter, token, phrase string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !time.Now().Before(a.sessions[token]) {
		fail(w, 401, "登录已过期")
		return
	}
	if !acceptedPhrase(phrase) {
		fail(w, 400, "输入的文字与确认短语不一致")
		return
	}
	if !a.consented {
		data, _ := json.Marshal(consentRecord{Version: consentVersion})
		if kernel.WriteAtomic(filepath.Join(a.dir, "consent.json"), data) != nil {
			fail(w, 500, "无法保存确认记录，请检查数据目录权限和剩余空间后重试")
			return
		}
		a.consented = true
	}
	reply(w, 200, ok)
}
