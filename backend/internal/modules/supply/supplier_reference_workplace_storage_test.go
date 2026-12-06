package supply_test

import (
	"context"

	"github.com/tesserix/helivanta/internal/modules/supply" //nolint:depguard // Own HTTP fixture injects only its published label reader.
	"github.com/tesserix/helivanta/internal/platform"
	"github.com/tesserix/helivanta/pkg/authz"
	"github.com/tesserix/helivanta/pkg/pagination"
)

type referenceWorkplaceModule struct {
	*supply.Module
	source authz.CurrentOperatingLocationGuard
}

func (m referenceWorkplaceModule) Routes(router *platform.Router, deps platform.Deps) {
	deps.OperatingLocations = m.source
	m.Module.Routes(router, deps)
}

type referenceWorkplaceSource func(context.Context, authz.OperatingLocationScope) (authz.OperatingLocationReference, error)

func (f referenceWorkplaceSource) CurrentOperatingLocation(ctx context.Context, scope authz.OperatingLocationScope) (authz.OperatingLocationReference, error) {
	return f(ctx, scope)
}
func (referenceWorkplaceSource) OperatingLocationChoices(context.Context, authz.GovernedIndependentEmployerRequest, pagination.Params) ([]authz.OperatingLocationChoice, error) {
	return nil, authz.ErrScopedAuthorizationUnavailable
}
