// Package api exposes the fixed internal HTTP composition surface to the app
// lifecycle. The nested implementation package remains the owner of canonical
// routes and handlers; this facade exists solely because Go's internal-package
// visibility prevents the composition root from importing that nested package
// directly.
package api

import (
	"net/http"

	internalapi "gemini-web-runtime/internal/api/internal"
	"gemini-web-runtime/internal/runtime"
)

type Server = internalapi.Server
type ServerConfig = internalapi.ServerConfig
type Routes = internalapi.Routes
type RoutesConfig = internalapi.RoutesConfig
type AuthConfig = internalapi.AuthConfig
type Authorizer = internalapi.Authorizer

func NewRoutes(runtimeService *runtime.Service, configs ...RoutesConfig) (*Routes, error) {
	return internalapi.NewRoutes(runtimeService, configs...)
}

func NewAuthorizer(config AuthConfig) (*Authorizer, error) {
	return internalapi.NewAuthorizer(config)
}

func NewServer(handler http.Handler, config ServerConfig) (*Server, error) {
	return internalapi.NewServer(handler, config)
}
