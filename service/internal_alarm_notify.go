package service

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"
)

var internalAlarmNotifyURL = common.GetEnvOrDefaultString("INTERNAL_ALARM_NOTIFY_URL", "")

// sendInternalChannelAlarm posts a channel notice to the internal alarm
// endpoint, which takes form params title/content and replies with plain text
// "success" or "fail" even on HTTP 200. User id 0 is a synthetic limiter
// subject: no real user has it, so the limit is independent of per-user ones.
func sendInternalChannelAlarm(notifyType string, render func(lang string) (string, string)) error {
	if internalAlarmNotifyURL == "" {
		return nil
	}
	canSend, err := CheckNotificationLimit(0, notifyType)
	if err != nil {
		return err
	}
	if !canSend {
		return nil
	}
	_, content := render("zh-CN")
	content += "\n时间: " + time.Now().Format(time.DateTime)
	body := url.Values{"title": {"AI 网关通知"}, "content": {content}}.Encode()

	var resp *http.Response
	if system_setting.EnableWorker() {
		resp, err = DoWorkerRequest(&WorkerRequest{
			URL:    internalAlarmNotifyURL,
			Key:    system_setting.WorkerValidKey,
			Method: http.MethodPost,
			Headers: map[string]string{
				"Content-Type": "application/x-www-form-urlencoded; charset=utf-8",
			},
			Body: []byte(body),
		})
	} else {
		if err := ValidateSSRFProtectedFetchURL(internalAlarmNotifyURL); err != nil {
			return fmt.Errorf("request reject: %v", err)
		}
		var req *http.Request
		req, err = http.NewRequest(http.MethodPost, internalAlarmNotifyURL, strings.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			resp, err = GetSSRFProtectedHTTPClient().Do(req)
		}
	}
	if err != nil {
		return fmt.Errorf("failed to send internal alarm request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("internal alarm request failed with status code: %d", resp.StatusCode)
	}
	reply, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return fmt.Errorf("failed to read internal alarm reply: %v", err)
	}
	if strings.TrimSpace(string(reply)) != "success" {
		return fmt.Errorf("internal alarm endpoint returned %q", strings.TrimSpace(string(reply)))
	}
	return nil
}
