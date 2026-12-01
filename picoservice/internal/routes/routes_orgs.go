package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"picoservice/internal/controllers"
)

func orgRoutes(
	orgs *controllers.OrgController,
	members *controllers.MembershipController,
	credentials *controllers.CredentialController,
	links *controllers.LinkController,
	media *controllers.MediaController,
	linkAnalytics *controllers.LinkAnalyticsController,
	analytics *controllers.AnalyticsController,
	requireUser func(http.Handler) http.Handler,
	requireOrg func(http.Handler) http.Handler,
) chi.Router {
	r := chi.NewRouter()

	r.With(requireUser).Get("/", orgs.List)
	r.With(requireUser).Head("/", orgs.List)
	r.With(requireUser).Post("/", orgs.Create)

	r.Route("/{orgID}", func(r chi.Router) {
		r.With(requireOrg).Get("/", orgs.Get)
		r.With(requireOrg).Head("/", orgs.Get)
		r.With(requireOrg).Patch("/", orgs.Update)
		r.Mount("/members", membershipRoutes(members, requireOrg))
		r.Mount("/links", linkRoutes(links, requireOrg))
		r.Mount("/media", mediaRoutes(media, requireOrg))
		r.Mount("/analytics", analyticsRoutes(analytics, linkAnalytics, requireOrg))

		r.With(requireOrg).Post("/shares", credentials.Create)
		r.With(requireOrg).Get("/shares", credentials.List)
		r.With(requireOrg).Head("/shares", credentials.List)
		r.With(requireOrg).Get("/shares/status", credentials.Status)
		r.With(requireOrg).Head("/shares/status", credentials.Status)
		r.With(requireOrg).Delete("/shares/{shareID}", credentials.Revoke)
		r.With(requireOrg).Get("/credentials", credentials.Credentials)
		r.With(requireOrg).Head("/credentials", credentials.Credentials)
	})

	return r
}
