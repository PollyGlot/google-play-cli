package main

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/commands/apps/accessiblecmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/addcmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/auditcmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/detailscmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/initcmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/listcmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/removecmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/apps/viewcmd"
	appstoreapkupload "github.com/PollyGlot/google-play-cli/v2/commands/appstore/apk/upload"
	appstorecatalogeventslist "github.com/PollyGlot/google-play-cli/v2/commands/appstore/catalog/events/list"
	appstorecatalogview "github.com/PollyGlot/google-play-cli/v2/commands/appstore/catalog/view"
	appstorecreate "github.com/PollyGlot/google-play-cli/v2/commands/appstore/create"
	appstoreimageupload "github.com/PollyGlot/google-play-cli/v2/commands/appstore/image/upload"
	appstorepolicyupload "github.com/PollyGlot/google-play-cli/v2/commands/appstore/policy/upload"
	appstorepublishstatusset "github.com/PollyGlot/google-play-cli/v2/commands/appstore/publishstatus/set"
	appstoresubmit "github.com/PollyGlot/google-play-cli/v2/commands/appstore/submit"
	"github.com/PollyGlot/google-play-cli/v2/commands/auth/doctor"
	"github.com/PollyGlot/google-play-cli/v2/commands/auth/list"
	"github.com/PollyGlot/google-play-cli/v2/commands/auth/login"
	"github.com/PollyGlot/google-play-cli/v2/commands/auth/logout"
	"github.com/PollyGlot/google-play-cli/v2/commands/auth/status"
	compliancedatasafetyset "github.com/PollyGlot/google-play-cli/v2/commands/compliance/datasafety/set"
	compliancedatasafetyvalidate "github.com/PollyGlot/google-play-cli/v2/commands/compliance/datasafety/validate"
	customappscreate "github.com/PollyGlot/google-play-cli/v2/commands/customapps/create"
	devicetierscreate "github.com/PollyGlot/google-play-cli/v2/commands/device-tiers/create"
	devicetierslist "github.com/PollyGlot/google-play-cli/v2/commands/device-tiers/list"
	devicetiersview "github.com/PollyGlot/google-play-cli/v2/commands/device-tiers/view"
	editsbegin "github.com/PollyGlot/google-play-cli/v2/commands/edits/begin"
	editscommit "github.com/PollyGlot/google-play-cli/v2/commands/edits/commit"
	editsdiscard "github.com/PollyGlot/google-play-cli/v2/commands/edits/discard"
	editsstatus "github.com/PollyGlot/google-play-cli/v2/commands/edits/status"
	editsvalidate "github.com/PollyGlot/google-play-cli/v2/commands/edits/validate"
	gamesachievementscreate "github.com/PollyGlot/google-play-cli/v2/commands/games/achievements/create"
	gamesachievementslist "github.com/PollyGlot/google-play-cli/v2/commands/games/achievements/list"
	gamesachievementsremove "github.com/PollyGlot/google-play-cli/v2/commands/games/achievements/remove"
	gamesachievementsset "github.com/PollyGlot/google-play-cli/v2/commands/games/achievements/set"
	gamesachievementsview "github.com/PollyGlot/google-play-cli/v2/commands/games/achievements/view"
	gamesleaderboardscreate "github.com/PollyGlot/google-play-cli/v2/commands/games/leaderboards/create"
	gamesleaderboardslist "github.com/PollyGlot/google-play-cli/v2/commands/games/leaderboards/list"
	gamesleaderboardsremove "github.com/PollyGlot/google-play-cli/v2/commands/games/leaderboards/remove"
	gamesleaderboardsset "github.com/PollyGlot/google-play-cli/v2/commands/games/leaderboards/set"
	gamesleaderboardsview "github.com/PollyGlot/google-play-cli/v2/commands/games/leaderboards/view"
	iapapply "github.com/PollyGlot/google-play-cli/v2/commands/iap/apply"
	iappull "github.com/PollyGlot/google-play-cli/v2/commands/iap/pull"
	metadataapply "github.com/PollyGlot/google-play-cli/v2/commands/metadata/apply"
	metadataimagesapply "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/apply"
	metadataimageslist "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/list"
	metadataimagespull "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/pull"
	metadataimagesvalidate "github.com/PollyGlot/google-play-cli/v2/commands/metadata/images/validate"
	metadatalist "github.com/PollyGlot/google-play-cli/v2/commands/metadata/list"
	metadatapull "github.com/PollyGlot/google-play-cli/v2/commands/metadata/pull"
	metadatavalidate "github.com/PollyGlot/google-play-cli/v2/commands/metadata/validate"
	ordersrefund "github.com/PollyGlot/google-play-cli/v2/commands/orders/refund"
	ordersview "github.com/PollyGlot/google-play-cli/v2/commands/orders/view"
	ordersvoided "github.com/PollyGlot/google-play-cli/v2/commands/orders/voided"
	recoveryaddtargeting "github.com/PollyGlot/google-play-cli/v2/commands/recovery/add-targeting"
	recoverycancel "github.com/PollyGlot/google-play-cli/v2/commands/recovery/cancel"
	recoverycreate "github.com/PollyGlot/google-play-cli/v2/commands/recovery/create"
	recoverydeploy "github.com/PollyGlot/google-play-cli/v2/commands/recovery/deploy"
	recoverylist "github.com/PollyGlot/google-play-cli/v2/commands/recovery/list"
	artifactslist "github.com/PollyGlot/google-play-cli/v2/commands/releases/artifacts/list"
	expansionset "github.com/PollyGlot/google-play-cli/v2/commands/releases/expansion-files/set"
	expansionupload "github.com/PollyGlot/google-play-cli/v2/commands/releases/expansion-files/upload"
	expansionview "github.com/PollyGlot/google-play-cli/v2/commands/releases/expansion-files/view"
	releasesgate "github.com/PollyGlot/google-play-cli/v2/commands/releases/gate"
	generateddownload "github.com/PollyGlot/google-play-cli/v2/commands/releases/generated/download"
	generatedlist "github.com/PollyGlot/google-play-cli/v2/commands/releases/generated/list"
	releaseslifecyclelist "github.com/PollyGlot/google-play-cli/v2/commands/releases/lifecycle/list"
	releaseslist "github.com/PollyGlot/google-play-cli/v2/commands/releases/list"
	releasesmappings "github.com/PollyGlot/google-play-cli/v2/commands/releases/mappings"
	"github.com/PollyGlot/google-play-cli/v2/commands/releases/promote"
	"github.com/PollyGlot/google-play-cli/v2/commands/releases/rollout"
	sharingupload "github.com/PollyGlot/google-play-cli/v2/commands/releases/sharing/upload"
	systemapkscreate "github.com/PollyGlot/google-play-cli/v2/commands/releases/system-apks/create"
	systemapksdownload "github.com/PollyGlot/google-play-cli/v2/commands/releases/system-apks/download"
	systemapkslist "github.com/PollyGlot/google-play-cli/v2/commands/releases/system-apks/list"
	systemapksview "github.com/PollyGlot/google-play-cli/v2/commands/releases/system-apks/view"
	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	versioncodenext "github.com/PollyGlot/google-play-cli/v2/commands/releases/version-code/next"
	reportsfamily "github.com/PollyGlot/google-play-cli/v2/commands/reports/familycmd"
	reportslist "github.com/PollyGlot/google-play-cli/v2/commands/reports/listcmd"
	reviewshistory "github.com/PollyGlot/google-play-cli/v2/commands/reviews/history"
	reviewslist "github.com/PollyGlot/google-play-cli/v2/commands/reviews/list"
	reviewsreply "github.com/PollyGlot/google-play-cli/v2/commands/reviews/reply"
	reviewsview "github.com/PollyGlot/google-play-cli/v2/commands/reviews/view"
	signingenroll "github.com/PollyGlot/google-play-cli/v2/commands/signing/enroll"
	signingrotate "github.com/PollyGlot/google-play-cli/v2/commands/signing/rotate"
	subscriptionsapply "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/apply"
	subscriptionspricesconvert "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/prices/convert"
	subscriptionspricesmigrate "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/prices/migrate"
	subscriptionspull "github.com/PollyGlot/google-play-cli/v2/commands/subscriptions/pull"
	teamgrantslist "github.com/PollyGlot/google-play-cli/v2/commands/team/grants/list"
	teamgrantsremove "github.com/PollyGlot/google-play-cli/v2/commands/team/grants/remove"
	teamgrantsset "github.com/PollyGlot/google-play-cli/v2/commands/team/grants/set"
	teampermissions "github.com/PollyGlot/google-play-cli/v2/commands/team/permissions"
	teamusersadd "github.com/PollyGlot/google-play-cli/v2/commands/team/users/add"
	teamuserslist "github.com/PollyGlot/google-play-cli/v2/commands/team/users/list"
	teamusersremove "github.com/PollyGlot/google-play-cli/v2/commands/team/users/remove"
	teamusersset "github.com/PollyGlot/google-play-cli/v2/commands/team/users/set"
	teamusersview "github.com/PollyGlot/google-play-cli/v2/commands/team/users/view"
	testerslist "github.com/PollyGlot/google-play-cli/v2/commands/testers/list"
	testersset "github.com/PollyGlot/google-play-cli/v2/commands/testers/set"
	tracksavailability "github.com/PollyGlot/google-play-cli/v2/commands/tracks/availability"
	trackscreate "github.com/PollyGlot/google-play-cli/v2/commands/tracks/create"
	trackslist "github.com/PollyGlot/google-play-cli/v2/commands/tracks/list"
	tracksview "github.com/PollyGlot/google-play-cli/v2/commands/tracks/view"
	vitalsanomalies "github.com/PollyGlot/google-play-cli/v2/commands/vitals/anomaliescmd"
	vitalserrors "github.com/PollyGlot/google-play-cli/v2/commands/vitals/errorscmd"
	vitalshealth "github.com/PollyGlot/google-play-cli/v2/commands/vitals/healthcmd"
	vitalsquery "github.com/PollyGlot/google-play-cli/v2/commands/vitals/query"
	vitalsreleases "github.com/PollyGlot/google-play-cli/v2/commands/vitals/releasescmd"
	"github.com/PollyGlot/google-play-cli/v2/commands/vitals/vitalscmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/reports"
)

func newAuthGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("auth", "Manage gplay credentials",
		login.NewCommand(boot),
		logout.NewCommand(boot),
		status.NewCommand(boot),
		list.NewCommand(boot),
		doctor.NewCommand(boot),
	)
}

func newAppsGroup(boot kernel.Boot) *cobra.Command {
	appsInit := initcmd.NewCommand(initcmd.Options{})
	appsInit.Example = strings.ReplaceAll(appsInit.Example, "gplay init", "gplay apps init")
	return kernel.Group("apps", "Manage Android packages registered with gplay",
		appsInit,
		addcmd.NewCommand(boot),
		listcmd.NewCommand(boot),
		accessiblecmd.NewCommand(boot),
		viewcmd.NewCommand(boot),
		detailscmd.NewCommand(boot),
		removecmd.NewCommand(boot),
		kernel.Experimental(auditcmd.NewCommand(boot)),
	)
}

func newReleasesGroup(boot kernel.Boot) *cobra.Command {
	mappings := kernel.Group("mappings", "Manage ProGuard/R8 deobfuscation mappings (symbolicate Play vitals crash stacks)",
		kernel.MarkMutating(releasesmappings.NewCommand(boot)),
	)

	sharing := kernel.Experimental(kernel.Group("sharing", "Upload builds to Internal App Sharing (private shareable links)",
		kernel.MarkMutating(sharingupload.NewCommand(boot)),
	))

	expansionFiles := kernel.Experimental(kernel.Group("expansion-files", "Manage legacy OBB expansion files (superseded by Play Asset Delivery)",
		kernel.MarkMutating(expansionupload.NewCommand(boot)),
		kernel.MarkMutating(expansionset.NewCommand(boot)),
		expansionview.NewCommand(boot),
	))

	generated := kernel.Experimental(kernel.Group("generated", "List and download the APKs Play generates from an AAB",
		generatedlist.NewCommand(boot),
		generateddownload.NewCommand(boot),
	))

	systemApks := kernel.Experimental(kernel.Group("system-apks", "Create, list and download system APK variants (device system images)",
		kernel.MarkMutating(systemapkscreate.NewCommand(boot)),
		systemapkslist.NewCommand(boot),
		systemapksview.NewCommand(boot),
		systemapksdownload.NewCommand(boot),
	))

	artifacts := kernel.Experimental(kernel.Group("artifacts", "List the APKs and App Bundles attached to an app",
		artifactslist.NewCommand(boot),
	))

	versionCode := kernel.Experimental(kernel.Group("version-code", "Compute versionCodes from what Play already holds",
		kernel.TableByDefault(versioncodenext.NewCommand(boot)),
	))

	return kernel.Group("releases", "Manage app releases (upload, promote, rollout)",
		kernel.MarkMutating(upload.NewCommand(boot)),
		kernel.MarkMutating(promote.NewCommand(boot)),
		kernel.MarkMutating(rollout.NewRolloutCommand(boot)),
		kernel.MarkMutating(rollout.NewHaltCommand(boot)),
		kernel.MarkMutating(rollout.NewResumeCommand(boot)),
		kernel.MarkMutating(rollout.NewCompleteCommand(boot)),
		kernel.Experimental(kernel.MarkMutating(releasesgate.NewCommand(boot))),
		releaseslist.NewCommand(boot),
		kernel.Experimental(kernel.Group("lifecycle", "Inspect release review and publication lifecycle states",
			releaseslifecyclelist.NewCommand(boot),
		)),
		mappings,
		sharing,
		expansionFiles,
		generated,
		systemApks,
		artifacts,
		versionCode,
	)
}

func newTracksGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("tracks", "Inspect and create release tracks (standard and custom closed)",
		trackslist.NewCommand(boot),
		tracksview.NewCommand(boot),
		kernel.MarkMutating(trackscreate.NewCommand(boot)),
		tracksavailability.NewCommand(boot),
	)
}

func newTestersGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("testers", "Manage the Google Groups authorized to test a track",
		testerslist.NewCommand(boot),
		kernel.MarkMutating(testersset.NewCommand(boot)),
	)
}

func newDeviceTiersGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("device-tiers", "Manage device tier configs (device-targeting for tiered delivery)",
		kernel.MarkMutating(devicetierscreate.NewCommand(boot)),
		devicetiersview.NewCommand(boot),
		devicetierslist.NewCommand(boot),
	))
}

func newRecoveryGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("recovery", "Manage app recovery actions (incident-response remediation for a bad release)",
		kernel.MarkMutating(recoverycreate.NewCommand(boot)),
		recoverylist.NewCommand(boot),
		kernel.MarkMutating(recoverydeploy.NewCommand(boot)),
		kernel.MarkMutating(recoverycancel.NewCommand(boot)),
		kernel.MarkMutating(recoveryaddtargeting.NewCommand(boot)),
	))
}

func newSigningGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("signing", "Manage Play App Signing with a self-hosted Cloud KMS key (enterprise key custody)",
		kernel.MarkMutating(signingenroll.NewCommand(boot)),
		kernel.MarkMutating(signingrotate.NewCommand(boot)),
	))
}

func newTeamGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("team", "Manage the Developer account's members and permissions (users, grants)",
		teampermissions.NewCommand(boot),
		kernel.Group("users", "List and manage the Developer account's members",
			teamuserslist.NewCommand(boot),
			teamusersview.NewCommand(boot),
			kernel.MarkMutating(teamusersadd.NewCommand(boot)),
			kernel.MarkMutating(teamusersset.NewCommand(boot)),
			kernel.MarkMutating(teamusersremove.NewCommand(boot)),
		),
		kernel.Group("grants", "List and manage members' per-app access",
			teamgrantslist.NewCommand(boot),
			kernel.MarkMutating(teamgrantsset.NewCommand(boot)),
			kernel.MarkMutating(teamgrantsremove.NewCommand(boot)),
		),
	)
}

func newCustomAppsGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("customapps", "Create managed Google Play private apps (organisation-scoped)",
		kernel.MarkMutating(customappscreate.NewCommand(boot)),
	))
}

func newAppStoreGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("appstore", "Alternative app store operations (catalog export, hosted app review)",
		kernel.MarkMutating(appstorecreate.NewCommand(boot)),
		kernel.Group("catalog", "Read Google Play's catalog export for app stores",
			appstorecatalogview.NewCommand(boot),
			kernel.Group("events", "Read the catalog update-event feed (incremental catalog sync)",
				appstorecatalogeventslist.NewCommand(boot),
			),
		),
		kernel.Group("apk", "Upload hosted app APKs",
			kernel.MarkMutating(appstoreapkupload.NewCommand(boot)),
		),
		kernel.Group("image", "Upload hosted app listing images",
			kernel.MarkMutating(appstoreimageupload.NewCommand(boot)),
		),
		kernel.Group("policy", "Upload hosted app policy declaration documents",
			kernel.MarkMutating(appstorepolicyupload.NewCommand(boot)),
		),
		kernel.Group("publish-status", "Manage a hosted app's storefront visibility (published or unpublished)",
			kernel.MarkMutating(appstorepublishstatusset.NewCommand(boot)),
		),
		kernel.MarkMutating(appstoresubmit.NewCommand(boot)),
	))
}

func newEditsGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("edits", "Manage explicit Edit transactions (begin, validate, commit, discard, status)",
		kernel.MarkMutating(editsbegin.NewCommand(boot)),
		kernel.MarkMutating(editscommit.NewCommand(boot)),
		kernel.MarkMutating(editsdiscard.NewCommand(boot)),
		editsstatus.NewCommand(boot),
		editsvalidate.NewCommand(boot),
	)
}

func newGamesGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("games", "Configure a game's Play Games Services resources (achievements, leaderboards)",
		kernel.Group("achievements", "Manage a game's achievement configurations (list/view/create/set/remove)",
			gamesachievementslist.NewCommand(boot),
			gamesachievementsview.NewCommand(boot),
			kernel.MarkMutating(gamesachievementscreate.NewCommand(boot)),
			kernel.MarkMutating(gamesachievementsset.NewCommand(boot)),
			kernel.MarkMutating(gamesachievementsremove.NewCommand(boot)),
		),
		kernel.Group("leaderboards", "Manage a game's leaderboard configurations (list/view/create/set/remove)",
			gamesleaderboardslist.NewCommand(boot),
			gamesleaderboardsview.NewCommand(boot),
			kernel.MarkMutating(gamesleaderboardscreate.NewCommand(boot)),
			kernel.MarkMutating(gamesleaderboardsset.NewCommand(boot)),
			kernel.MarkMutating(gamesleaderboardsremove.NewCommand(boot)),
		),
	))
}

func newOrdersGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("orders", "Look up, refund and reconcile Google Play orders (admin commerce surface)",
		ordersview.NewCommand(boot),
		ordersvoided.NewCommand(boot),
		kernel.MarkMutating(ordersrefund.NewCommand(boot)),
	))
}

func newSubscriptionsGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("subscriptions", "Pull and apply the app's subscription catalog as files (declarative)",
		subscriptionspull.NewCommand(boot),
		kernel.MarkMutating(subscriptionsapply.NewCommand(boot)),
		kernel.Group("prices", "Pricing helpers for the subscription catalog",
			subscriptionspricesconvert.NewCommand(boot),
			kernel.MarkMutating(subscriptionspricesmigrate.NewCommand(boot)),
		),
	))
}

func newIAPGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("iap", "Pull and apply the app's one-time-product catalog as files (declarative)",
		iappull.NewCommand(boot),
		kernel.MarkMutating(iapapply.NewCommand(boot)),
	))
}

func newReviewsGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("reviews", "Read and reply to user reviews",
		reviewslist.NewCommand(boot),
		kernel.MarkMutating(reviewsreply.NewCommand(boot)),
		reviewsview.NewCommand(boot),
		kernel.Experimental(kernel.WithScope(reviewshistory.NewCommand(boot), token.StorageReadOnlyScope)),
	)
}

func newReportsGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Experimental(kernel.Group("reports", "Read the monthly Bulk reports (installs, ...) from the Reporting bucket",
		kernel.WithScope(reportslist.NewCommand(boot), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.Installs), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.Ratings), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.Crashes), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.StorePerformance), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.SubscriptionStats), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.Earnings), token.StorageReadOnlyScope),
		kernel.WithScope(reportsfamily.NewCommand(boot, reports.Sales), token.StorageReadOnlyScope),
	))
}

func newVitalsGroup(boot kernel.Boot) *cobra.Command {
	leaves := []*cobra.Command{vitalsquery.NewCommand(boot)}
	for _, spec := range vitalscmd.Presets {
		leaves = append(leaves, vitalscmd.NewPresetCommand(boot, spec))
	}
	leaves = append(leaves,
		vitalserrors.NewCommand(boot),
		vitalsanomalies.NewCommand(boot),
		kernel.Experimental(vitalsreleases.NewCommand(boot)),
		kernel.Experimental(vitalshealth.NewCommand(boot)),
	)
	return withReportingScope(kernel.Group("vitals", "Read post-launch quality signals (crashes, ANRs, …) from Play vitals", leaves...))
}

func withReportingScope(c *cobra.Command) *cobra.Command {
	kids := c.Commands()
	if len(kids) == 0 {
		return kernel.WithScope(c, token.ReportingScope)
	}
	for _, k := range kids {
		withReportingScope(k)
	}
	return c
}

func newMetadataGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("metadata", "Manage Store front Listings (per-locale title/description/video)",
		metadatalist.NewCommand(boot),
		metadatapull.NewCommand(boot),
		metadatavalidate.NewCommand(boot),
		kernel.MarkMutating(metadataapply.NewCommand(boot)),
		kernel.Group("images", "Manage Store images (per-locale icon, feature graphic, screenshots)",
			metadataimageslist.NewCommand(boot),
			metadataimagespull.NewCommand(boot),
			metadataimagesvalidate.NewCommand(boot),
			kernel.MarkMutating(metadataimagesapply.NewCommand(boot)),
		),
	)
}

func newComplianceGroup(boot kernel.Boot) *cobra.Command {
	return kernel.Group("compliance", "Manage an app's regulatory declarations (Data Safety, ...)",
		kernel.Group("datasafety", "Push and validate the app's Data Safety declaration (write-only)",
			compliancedatasafetyvalidate.NewCommand(boot),
			kernel.MarkMutating(compliancedatasafetyset.NewCommand(boot)),
		),
	)
}
