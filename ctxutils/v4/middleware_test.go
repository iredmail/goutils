package ctxutils

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
)

func TestRejectInvalidPathEncoding(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Use(RejectInvalidPathEncoding)
	app.Get("/string/:value", func(ctx fiber.Ctx) error {
		isEmpty, value := ParamString(ctx, "value")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/pair/:a/:b", func(ctx fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"a": ctx.Params("a"), "b": ctx.Params("b")})
	})
	app.Connect("/*", func(ctx fiber.Ctx) error {
		return ctx.SendString(ctx.Params("*"))
	})

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
		json       bool
	}{
		{name: "非法转义", path: "/string/%zz", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "末尾不完整转义", path: "/string/end%2", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "末尾百分号", path: "/string/100%", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "连续百分号", path: "/string/%%", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "转义出非法 UTF-8", path: "/string/%FF", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "原始非法 UTF-8", path: "/string/" + string([]byte{0xff}), wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "被 .. 段移除的非法 UTF-8", path: "/pair/a/%FF/../b", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "被编码的 .. 段移除的非法 UTF-8", path: "/pair/a/%FF/%2E%2E/b", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "未匹配路由也在路由前拒绝", path: "/nope/%zz", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "absolute-form 非法转义", path: "http://example.com/string/%zz", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "authority-form 非法转义", method: fiber.MethodConnect, path: "bad%zzhost:443", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "authority-form 非法 UTF-8", method: fiber.MethodConnect, path: "bad%FFhost:443", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "authority-form 原始非法 UTF-8", method: fiber.MethodConnect, path: "bad" + string([]byte{0xff}) + "host:443", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "authority-form 被 .. 段移除的非法转义", method: fiber.MethodConnect, path: "a/../%zz", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_URL_ENCODING"},
		{name: "字面百分号序列", path: "/string/%25zz", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"%zz"}`, json: true},
		{name: "query 里的非法转义", path: "/string/ok?q=%zz", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"ok"}`, json: true},
		{name: "absolute-form 字面百分号序列", path: "http://example.com/string/%25zz", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"%zz"}`, json: true},
		{name: "absolute-form 主机带转义", path: "http://ex%61mple.com/string/ok", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"ok"}`, json: true},
		{name: "absolute-form 路径合法且 query 含非法转义", path: "http://example.com/string/ok?q=/a%zz", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"ok"}`, json: true},
		{name: "authority-form 字面百分号序列", method: fiber.MethodConnect, path: "bad%25zzhost:443", wantStatus: fiber.StatusOK, wantBody: "bad%zzhost:443"},
		{name: "authority-form 合法", method: fiber.MethodConnect, path: "[::1]:443", wantStatus: fiber.StatusOK, wantBody: "[::1]:443"},
		{name: "absolute-form 没有路径时放行", path: "http://example.com", wantStatus: fiber.StatusMethodNotAllowed},
		{name: "absolute-form 空路径且 query 含非法转义时放行", path: "http://example.com?q=/a%zz", wantStatus: fiber.StatusMethodNotAllowed},
		{name: "asterisk-form 放行", method: fiber.MethodOptions, path: "*", wantStatus: fiber.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := tt.method
			if method == "" {
				method = fiber.MethodGet
			}

			status, body := requestRawV4(t, app, method, tt.path)
			assert.Equal(t, tt.wantStatus, status)
			if tt.wantBody == "" {
				return
			}

			if tt.json {
				assert.JSONEq(t, tt.wantBody, body)
			} else {
				assert.Equal(t, tt.wantBody, body)
			}
		})
	}

	resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, "/string/Hello%20WORLD", nil))
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"empty":false,"value":"Hello WORLD"}`, body)
}

// TestRejectInvalidPathEncodingWithoutUnescapePath 固定前提：未启用 UnescapePath 时
// 中间件仍按解码后的路径判断，会拒绝 Fiber 本来接受的 %FF。
func TestRejectInvalidPathEncodingWithoutUnescapePath(t *testing.T) {
	app := fiber.New()
	app.Use(RejectInvalidPathEncoding)
	app.Get("/string/:value", func(ctx fiber.Ctx) error {
		isEmpty, value := ParamString(ctx, "value")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})

	status, body := requestRawV4(t, app, fiber.MethodGet, "/string/%FF")
	assert.Equal(t, fiber.StatusBadRequest, status)
	assert.Equal(t, "INVALID_URL_ENCODING", body)

	status, body = requestRawV4(t, app, fiber.MethodGet, "/string/ok")
	assert.Equal(t, fiber.StatusOK, status)
	assert.JSONEq(t, `{"empty":false,"value":"ok"}`, body)
}
