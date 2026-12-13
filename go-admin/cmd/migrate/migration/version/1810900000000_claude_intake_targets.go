package version

import (
	"runtime"

	"go-admin/cmd/migrate/migration"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	// Reuse the idempotent site backfill to reserve the newly registered
	// categories on installations which already have managed intake targets.
	migration.Migrate.ForApp("nasub-pool-intake").SetVersion(migration.GetFilename(file), addPoolIntakeTargets)
}
