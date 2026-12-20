package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
)

const maxJSONBody = 64 << 10 // 64 KiB，足够当前所有 JSON 表单

type dataEnvelope struct {
	Data any `json:"data"`
}

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		// 响应头已写出，此处只能记录，不能再改状态码。
		log.Printf("write json: %v", err)
	}
}

func writeData(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, dataEnvelope{Data: data})
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(w, status, errorEnvelope{Error: errorPayload{Code: code, Message: message, Fields: fields}})
}

// decodeJSON 读取一个限定大小的 JSON 对象，拒绝未知字段和多余内容。
// 它只在失败时写出错误响应，返回值表示是否可继续处理。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	contentType := r.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "请使用 Content-Type: application/json 提交请求。", nil)
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求内容过大。", nil)
			return false
		}
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "请求内容不是有效的 JSON，或包含了不支持的字段。", nil)
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "一次请求只能提交一个 JSON 对象。", nil)
		return false
	}
	return true
}

// fail 统一记录内部错误并返回不泄露 SQL/堆栈细节的用户提示。
func fail(w http.ResponseWriter, context string, err error) {
	log.Printf("internal error (%s): %v", context, err)
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时出了点问题，请稍后重试。", nil)
}
