package ctxutils

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
)

func TestJSONHelpers(t *testing.T) {
	tests := []struct {
		name    string
		handler fiber.Handler
		want    string
	}{
		{name: "error", handler: func(ctx fiber.Ctx) error { return JSONError(ctx, errors.New("bad")) }, want: `{"_success":false,"_msg":"bad"}`},
		{name: "error map", handler: func(ctx fiber.Ctx) error {
			return JSONErrorMap(ctx, fiber.Map{"data": 1}, "bad")
		}, want: `{"_success":false,"_msg":"bad","data":1}`},
		{name: "invalid parameter", handler: func(ctx fiber.Ctx) error {
			return JSONErrorInvalidParamValue(ctx, "email", errors.New("bad"))
		}, want: `{"_success":false,"_parameter":"email","_msg":"bad"}`},
		{name: "internal error", handler: JSONInternalServerError, want: `{"_success":false,"_msg":"INTERNAL_SERVER_ERROR"}`},
		{name: "error string", handler: func(ctx fiber.Ctx) error { return JSONErrorString(ctx, "BAD") }, want: `{"_success":false,"_msg":"BAD"}`},
		{name: "success", handler: JSONSuccess, want: `{"_success":true,"_msg":""}`},
		{name: "success message", handler: func(ctx fiber.Ctx) error { return JSONSuccessMsg(ctx, "ok") }, want: `{"_success":true,"_msg":"ok"}`},
		{name: "success map", handler: func(ctx fiber.Ctx) error {
			return JSONSuccessMap(ctx, fiber.Map{"data": 1}, "ok")
		}, want: `{"_success":true,"_msg":"ok","data":1}`},
		{name: "success data", handler: func(ctx fiber.Ctx) error {
			return JSONSuccessData(ctx, []string{"a"})
		}, want: `{"_success":true,"data":["a"]}`},
		{name: "duplicate", handler: JSONIsDuplicate, want: `{"_success":true,"_is_duplicated":true,"_msg":"Duplicate"}`},
		{name: "not duplicate", handler: JSONIsNotDuplicate, want: `{"_success":true,"_is_duplicated":false,"_msg":""}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New(fiber.Config{UnescapePath: true})
			app.Get("/", tt.handler)
			resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, "/", nil))
			assert.Equal(t, fiber.StatusOK, resp.StatusCode)
			assert.JSONEq(t, tt.want, body)
		})
	}
}

func TestRedirectHelpers(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/string", func(ctx fiber.Ctx) error {
		return RedirectWithString(ctx, "/next", "a b")
	})
	app.Get("/string-query", func(ctx fiber.Ctx) error {
		return RedirectWithString(ctx, "/next?x=1", "a b")
	})
	app.Get("/string-fragment", func(ctx fiber.Ctx) error {
		return RedirectWithString(ctx, "/next#section", "a b")
	})
	app.Get("/error", func(ctx fiber.Ctx) error {
		return RedirectWithError(ctx, "/next", errors.New("bad"))
	})
	app.Get("/nil-error", func(ctx fiber.Ctx) error {
		return RedirectWithError(ctx, "/next", nil)
	})

	tests := []struct {
		path         string
		wantLocation string
	}{
		{path: "/string", wantLocation: "/next?msg=a+b"},
		{path: "/string-query", wantLocation: "/next?x=1&msg=a+b"},
		{path: "/string-fragment", wantLocation: "/next?msg=a+b"},
		{path: "/error", wantLocation: "/next?msg=bad"},
		{path: "/nil-error", wantLocation: "/next"},
	}

	for _, tt := range tests {
		resp, _ := requestV4(t, app, httptest.NewRequest(http.MethodGet, tt.path, nil))
		assert.Equal(t, fiber.StatusSeeOther, resp.StatusCode)
		assert.Equal(t, tt.wantLocation, resp.Header.Get("Location"))
	}
}

func TestMiscHelpers(t *testing.T) {
	app := fiber.New(fiber.Config{UnescapePath: true})
	app.Get("/empty", ReplyEmptyOK)
	app.Get("/user/:id", func(ctx fiber.Ctx) error {
		return ctx.SendString(RouteURI(ctx, "user", fiber.Map{"id": "42"}))
	}).Name("user")
	app.Get("/missing", func(ctx fiber.Ctx) error {
		return ctx.SendString(RouteURI(ctx, "missing", nil))
	})

	resp, body := requestV4(t, app, httptest.NewRequest(http.MethodGet, "/empty", nil))
	assert.Equal(t, fiber.StatusOK, resp.StatusCode)
	assert.Empty(t, body)

	_, body = requestV4(t, app, httptest.NewRequest(http.MethodGet, "/user/42", nil))
	assert.Equal(t, "/user/42", body)

	_, body = requestV4(t, app, httptest.NewRequest(http.MethodGet, "/missing", nil))
	assert.Equal(t, "/", body)
}
