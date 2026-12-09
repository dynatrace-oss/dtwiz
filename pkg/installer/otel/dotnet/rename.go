package dotnet

import (
	"os"
	"time"

	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Seams replaced in tests.
var (
	renameFn    = os.Rename
	renameDelay = 250 * time.Millisecond
)

// renameAttempts bounds the retries to about five seconds in total.
const renameAttempts = 20

// renameWithRetry renames from to to and retries while the error is
// transient. On Windows a directory cannot be renamed while any file in it is
// open, and virus scanners and the search indexer open freshly extracted
// DLLs for a short time. On other platforms no error is transient.
func renameWithRetry(from, to string) error {
	for attempt := 1; ; attempt++ {
		err := renameFn(from, to)
		if err == nil || attempt == renameAttempts || !isTransientRenameError(err) {
			return err
		}
		logger.Debug("rename failed, retrying", "from", from, "to", to, "attempt", attempt, "err", err)
		time.Sleep(renameDelay)
	}
}
