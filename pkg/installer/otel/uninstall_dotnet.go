package otel

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Seams replaced in tests.
var dotnetRootFn = dotnet.DefaultRoot

// dotnetCleaner plugs .NET into the runtime uninstall flow. It stops only the
// services dtwiz launched: a process counts when its PID and start time both
// match a record written at launch, so a process the user started from the
// same library, or one that reused a PID, is never touched.
type dotnetCleaner struct{}

func (dotnetCleaner) Label() string { return ".NET" }

// DetectProcesses implements RuntimeCleaner. With the DTWIZ_DOTNET_OTEL flag
// off it returns nil and reads nothing. A failed process scan yields nil
// (runtime skipped); no records yield an empty list.
func (dotnetCleaner) DetectProcesses() []DetectedProcess {
	if !featureflags.IsEnabled(featureflags.DotNetOtel) {
		return nil
	}
	matched, _, ok := scanDotnetServices()
	if !ok {
		return nil
	}
	return matched
}

// scanDotnetServices compares the recorded services with the running
// processes. matched are processes proven to be launched by dtwiz; unverified
// are recorded services whose PID is running but whose start time could not be
// compared, which are left alone. ok is false when the process list could not
// be read.
func scanDotnetServices() (matched []DetectedProcess, unverified []dotnet.ServiceRecord, ok bool) {
	matched = make([]DetectedProcess, 0)
	path, err := dotnetRecordPathFn()
	if err != nil {
		return matched, nil, true
	}
	records, err := dotnet.ReadRecords(path)
	if err != nil {
		logger.Debug("ignoring unreadable dotnet service record", "path", path, "err", err)
	}
	if len(records) == 0 {
		return matched, nil, true
	}
	all := listProcessesFn()
	if all == nil {
		return nil, nil, false
	}
	running := make(map[int]DetectedProcess, len(all))
	for _, p := range all {
		running[p.PID] = p
	}
	for _, rec := range records {
		p, alive := running[rec.PID]
		if !alive {
			continue
		}
		started, err := dotnetStartTimeFn(rec.PID)
		switch {
		case err != nil || rec.Started.IsZero():
			logger.Debug("cannot verify recorded dotnet service", "service", rec.Name, "pid", rec.PID, "err", err)
			unverified = append(unverified, rec)
		case dotnet.SameStart(rec.Started, started):
			// The shared preview prints Command: lead with the service name.
			p.Command = rec.Name + ": " + p.Command
			matched = append(matched, p)
		default:
			logger.Debug("recorded dotnet PID belongs to another process", "service", rec.Name, "pid", rec.PID)
		}
	}
	return matched, unverified, true
}

// findDotnetArtifacts returns the files and directories dtwiz added for .NET
// that exist: the instrumentation, the service logs and the launch record.
func findDotnetArtifacts() []string {
	var candidates []string
	if root, err := dotnetRootFn(); err == nil {
		candidates = append(candidates, root)
	}
	if logs, err := dotnetLogDirFn(); err == nil {
		candidates = append(candidates, logs)
	}
	if rec, err := dotnetRecordPathFn(); err == nil {
		candidates = append(candidates, rec)
	}
	var found []string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			found = append(found, c)
		}
	}
	return found
}

// printDotnetUninstallSection lists what will be removed and any recorded
// services that cannot be stopped automatically. The processes that will be
// stopped are listed by the shared runtime section.
func printDotnetUninstallSection(paths []string, unverified []dotnet.ServiceRecord) {
	if len(paths) > 0 {
		fmt.Println("  .NET instrumentation files that will be removed:")
		for _, p := range paths {
			fmt.Printf("    ")
			display.ColorError.Printf("rm -rf %s\n", p)
		}
		fmt.Println()
	}
	if len(unverified) > 0 {
		fmt.Println("  Services launched by dtwiz that are still running but cannot be verified (they will not be stopped; stop them yourself):")
		for _, r := range unverified {
			fmt.Printf("    %s  (PID %d)\n", r.Name, r.PID)
		}
		fmt.Println()
	}
}

// removeDotnetArtifacts removes the listed paths after the services were
// stopped. Failures are reported per path and do not stop the others. The
// user's projects are never touched.
func removeDotnetArtifacts(paths []string) {
	recordPath, _ := dotnetRecordPathFn()
	for _, p := range paths {
		var err error
		if p == recordPath {
			err = dotnet.RemoveRecordFile(p)
		} else {
			err = removeWithRetry(p)
		}
		if err != nil {
			display.StepWarn(fmt.Sprintf("Could not remove %s", p), err.Error())
			continue
		}
		display.Detail("removed %s", p)
	}
	// The directory that held them is shared with other runtimes: only an
	// empty one goes.
	if root, err := dotnetRootFn(); err == nil {
		removeIfEmpty(filepath.Dir(root))
	}
}
