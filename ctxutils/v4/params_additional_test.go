package ctxutils

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func requestV4(t *testing.T, app *fiber.App, req *http.Request) (*http.Response, string) {
	t.Helper()

	resp, err := app.Test(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp, string(body)
}

// requestRawV4 直接把 path 作为请求目标交给 Fiber，不经过 fasthttp 的请求行校验，
// 因此能覆盖线上到不了 Fiber 的目标形态。
func requestRawV4(t *testing.T, app *fiber.App, method, path string) (int, string) {
	t.Helper()

	var req fasthttp.Request
	req.Header.SetMethod(method)
	req.Header.SetHost("example.com")
	req.SetRequestURI(path)

	var requestCtx fasthttp.RequestCtx
	requestCtx.Init(&req, nil, nil)
	app.Handler()(&requestCtx)

	return requestCtx.Response.StatusCode(), string(requestCtx.Response.Body())
}

func TestParamDomainPageAndUUID(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/domain/:domain", func(ctx fiber.Ctx) error {
		domain, err := ParamDomain(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(domain)
	})
	app.Get("/page/:page", func(ctx fiber.Ctx) error {
		return ctx.SendString(strconv.Itoa(ParamPage(ctx)))
	})
	app.Get("/uuid/:uuid", func(ctx fiber.Ctx) error {
		value, valid := ParamUUID(ctx)

		return ctx.JSON(fiber.Map{"valid": valid, "value": value})
	})
	app.Get("/license/:license_key", func(ctx fiber.Ctx) error {
		key, err := ParamUUIDLicenseKey(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(key)
	})

	uuid := "550e8400-e29b-41d4-a716-446655440000"
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
		json       bool
	}{
		{name: "domain", path: "/domain/Example.COM", wantStatus: fiber.StatusOK, wantBody: "example.com"},
		{name: "invalid domain", path: "/domain/invalid", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_DOMAIN"},
		{name: "page", path: "/page/3", wantStatus: fiber.StatusOK, wantBody: "3"},
		{name: "page minimum", path: "/page/0", wantStatus: fiber.StatusOK, wantBody: "1"},
		{name: "UUID", path: "/uuid/" + uuid, wantStatus: fiber.StatusOK, wantBody: `{"valid":true,"value":"` + uuid + `"}`, json: true},
		{name: "invalid UUID", path: "/uuid/not-a-uuid", wantStatus: fiber.StatusOK, wantBody: `{"valid":false,"value":"not-a-uuid"}`, json: true},
		{name: "license key", path: "/license/" + uuid, wantStatus: fiber.StatusOK, wantBody: "550E8400-E29B-41D4-A716-446655440000"},
		{name: "invalid license key", path: "/license/invalid", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_LICENSE_KEY"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, tt.path, nil))
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			if tt.json {
				assert.JSONEq(t, tt.wantBody, body)
			} else {
				assert.Equal(t, tt.wantBody, body)
			}
		})
	}
}

func TestQueryHelpers(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/string", func(ctx fiber.Ctx) error {
		isEmpty, value := QueryString(ctx, "q", "Fallback")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/string-empty-name", func(ctx fiber.Ctx) error {
		isEmpty, value := QueryString(ctx, "", "Default VALUE")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/pagination", func(ctx fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"page": QueryPage(ctx), "limit": QueryLimit(ctx, 25)})
	})
	app.Get("/domain", func(ctx fiber.Ctx) error {
		domain, err := QueryDomain(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(domain)
	})

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
		json       bool
	}{
		{name: "query string", path: "/string?q=%20Hello%20", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"Hello"}`, json: true},
		{name: "query string default", path: "/string", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"Fallback"}`, json: true},
		{name: "query string empty", path: "/string?q=%20%20", wantStatus: fiber.StatusOK, wantBody: `{"empty":true,"value":""}`, json: true},
		{name: "query string empty name", path: "/string-empty-name", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"Default VALUE"}`, json: true},
		{name: "page and limit", path: "/pagination?page=3&limit=10", wantStatus: fiber.StatusOK, wantBody: `{"page":3,"limit":10}`, json: true},
		{name: "page and limit defaults", path: "/pagination?page=0&limit=0", wantStatus: fiber.StatusOK, wantBody: `{"page":1,"limit":25}`, json: true},
		{name: "limit maximum", path: "/pagination?limit=501", wantStatus: fiber.StatusOK, wantBody: `{"page":1,"limit":50}`, json: true},
		{name: "query domain", path: "/domain?domain=Example.COM", wantStatus: fiber.StatusOK, wantBody: "example.com"},
		{name: "invalid query domain", path: "/domain?domain=invalid", wantStatus: fiber.StatusBadRequest, wantBody: "INVALID_EMAIL_DOMAIN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, tt.path, nil))
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			if tt.json {
				assert.JSONEq(t, tt.wantBody, body)
			} else {
				assert.Equal(t, tt.wantBody, body)
			}
		})
	}
}

func TestMalformedPercentEscapesFollowFiberSemantics(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/string/:value", func(ctx fiber.Ctx) error {
		isEmpty, value := ParamString(ctx, "value")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/email/:email", func(ctx fiber.Ctx) error {
		addr, err := ParamEmail(ctx)
		if err != nil {
			return ctx.Status(fiber.StatusBadRequest).SendString(err.Error())
		}

		return ctx.SendString(addr)
	})

	for _, path := range []string{"/string/%zz", "/string/%25zz"} {
		status, body := requestRawV4(t, app, fiber.MethodGet, path)
		assert.Equal(t, fiber.StatusOK, status)
		assert.JSONEq(t, `{"empty":false,"value":"%zz"}`, body)
	}

	status, body := requestRawV4(t, app, fiber.MethodGet, "/email/user%zz@example.com")
	assert.Equal(t, fiber.StatusOK, status)
	assert.Equal(t, "user%zz@example.com", body)
}

func TestEncodedSlashAndDotSegmentsFollowFiberSemantics(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/value/:value", func(ctx fiber.Ctx) error {
		isEmpty, value := ParamString(ctx, "value")

		return ctx.JSON(fiber.Map{"empty": isEmpty, "value": value})
	})
	app.Get("/pair/:a/:b", func(ctx fiber.Ctx) error {
		return ctx.JSON(fiber.Map{"a": ctx.Params("a"), "b": ctx.Params("b")})
	})
	app.Get("/files/*", func(ctx fiber.Ctx) error {
		return ctx.SendString(ctx.Params("*"))
	})
	app.Get("/plus/+", func(ctx fiber.Ctx) error {
		return ctx.SendString(ctx.Params("+"))
	})

	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
		json       bool
	}{
		{name: "encoded slash splits the segment", path: "/value/a%2Fb", wantStatus: fiber.StatusNotFound},
		{name: "encoded slash reaches a deeper route", path: "/pair/a%2Fb", wantStatus: fiber.StatusOK, wantBody: `{"a":"a","b":"b"}`, json: true},
		{name: "literal encoded slash stays in one parameter", path: "/value/%252F", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"%2F"}`, json: true},
		{name: "encoded current segment is removed", path: "/pair/a/%2E/b", wantStatus: fiber.StatusOK, wantBody: `{"a":"a","b":"b"}`, json: true},
		{name: "encoded parent segment is removed", path: "/pair/x/%2E%2E/a/b", wantStatus: fiber.StatusOK, wantBody: `{"a":"a","b":"b"}`, json: true},
		{name: "dots inside a parameter are kept", path: "/value/x%2E%2E", wantStatus: fiber.StatusOK, wantBody: `{"empty":false,"value":"x.."}`, json: true},
		{name: "wildcard keeps the encoded slash", path: "/files/a%2Fb", wantStatus: fiber.StatusOK, wantBody: "a/b"},
		{name: "plus parameter keeps the encoded slash", path: "/plus/a%2Fb", wantStatus: fiber.StatusOK, wantBody: "a/b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, tt.path, nil))
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
			if tt.json {
				assert.JSONEq(t, tt.wantBody, body)
			} else if tt.wantBody != "" {
				assert.Equal(t, tt.wantBody, body)
			}
		})
	}
}
