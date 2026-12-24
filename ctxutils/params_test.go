package ctxutils

import (
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParamEmailPlusInLocalPart(t *testing.T) {
	app := fiber.New()
	app.Get("/with/:email", func(ctx *fiber.Ctx) error {
		addr, err := ParamEmail(ctx)
		if err != nil {
			return ctx.SendStatus(fiber.StatusBadRequest)
		}

		return ctx.SendString(addr)
	})
	app.Get("/without/:email", func(ctx *fiber.Ctx) error {
		addr, err := ParamEmailWithoutExt(ctx)
		if err != nil {
			return ctx.SendStatus(fiber.StatusBadRequest)
		}

		return ctx.SendString(addr)
	})

	tests := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{name: "ParamEmail accepts address without plus", path: "/with/User@Example.COM", want: "user@example.com"},
		{name: "ParamEmail preserves extension", path: "/with/User%2BExt@Example.COM", want: "user+Ext@example.com"},
		{name: "ParamEmail rejects leading plus", path: "/with/%2Buser@example.com", wantErr: true},
		{name: "ParamEmailWithoutExt accepts address without plus", path: "/without/User@Example.COM", want: "user@example.com"},
		{name: "ParamEmailWithoutExt strips extension", path: "/without/User%2BExt@Example.COM", want: "user@example.com"},
		{name: "ParamEmailWithoutExt rejects leading plus", path: "/without/%2Buser@example.com", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := app.Test(httptest.NewRequest(fiber.MethodGet, tt.path, nil))
			require.NoError(t, err)

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			if tt.wantErr {
				assert.Equal(t, fiber.StatusBadRequest, resp.StatusCode)
			} else {
				assert.Equal(t, fiber.StatusOK, resp.StatusCode)
				assert.Equal(t, tt.want, string(body))
			}
		})
	}
}
