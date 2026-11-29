package server

import (
	"github.com/labstack/echo/v5"
	"go.uber.org/fx"
)

type Route interface {
	Register(api *echo.Group)
}

type RegisterRoutesParams struct {
	fx.In
	API    *echo.Group
	Routes []Route `group:"routes"`
}

func RegisterRoutes(p RegisterRoutesParams) {
	for _, r := range p.Routes {
		r.Register(p.API)
	}
}
