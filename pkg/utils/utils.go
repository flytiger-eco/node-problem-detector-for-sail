// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/hgml"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
	"github.com/mitchellh/go-ps"
)

var ProcPath = "/proc"

// AlixpuDriverProcPath is the device information directory exported by the PPU (alixpu) driver,
// structured as /proc/driver/alixpu/ppus/<PCI>/information, where each subdirectory name is a PCI address.
var AlixpuDriverProcPath = "/proc/driver/alixpu/ppus"

// AlixpuProcPath returns the PPU device information directory. The ALIXPU_DRIVER_PROC_PATH
// env var takes precedence when non-empty (e2e only: points to a fake topology directory on nodes without the alixpu driver);
// production never sets it, so behavior is unchanged.
func AlixpuProcPath() string {
	if p := os.Getenv("ALIXPU_DRIVER_PROC_PATH"); p != "" {
		return p
	}
	return AlixpuDriverProcPath
}

func GetNodeName() string {
	return os.Getenv("NODE_NAME")
}

// GetSystemBootTimestamp returns the system boot timestamp (uint64 in seconds)
func GetSystemBootTimestamp() (uint64, error) {
	// Read the /proc/uptime file
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0, fmt.Errorf("failed to read /proc/uptime: %w", err)
	}

	// Parse the file content (the first field is the system uptime in seconds)
	parts := strings.Fields(string(data))
	if len(parts) < 1 {
		return 0, fmt.Errorf("unexpected format of /proc/uptime")
	}

	// Convert the uptime to a float
	uptimeSeconds, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0, fmt.Errorf("failed to parse uptime: %w", err)
	}

	// Compute the boot timestamp (current time - uptime)
	currentTimestamp := time.Now().Unix()
	bootTimestamp := currentTimestamp - int64(uptimeSeconds)

	// Ensure the timestamp is valid
	if bootTimestamp < 0 {
		return 0, fmt.Errorf("calculated boot timestamp is negative")
	}

	return uint64(bootTimestamp), nil
}

// ParsePpusFromProcFile walks /proc/driver/alixpu/ppus/<PCI>/information,
// parses all PPU devices on the node, and returns a DeviceList with DeviceType ppu.
// Each subdirectory name is a PCI address, serving as the authoritative PCI source; the information file supplements
// fields such as Model / PPU UUID / Device Minor.
func ParsePpusFromProcFile(logger logr.Logger) (*specs.DeviceList, error) {
	var lineRegex = regexp.MustCompile(`^([^:]+):\s*(.+?)\s*$`)

	if _, err := os.Stat(AlixpuProcPath()); os.IsNotExist(err) {
		// A missing directory means the node has no PPUs;
		// this is not an error, so return an empty device list to avoid misleading ERROR logs upstream.
		logger.V(5).Info("alixpu driver proc path not found, no ppu on this node", "path", AlixpuProcPath())
		return &specs.DeviceList{
			Devices: []specs.Device{},
			Type:    specs.DeviceTypePPU,
		}, nil
	}

	deviceList := &specs.DeviceList{
		Devices: []specs.Device{},
		Type:    specs.DeviceTypePPU,
	}

	entries, err := os.ReadDir(AlixpuProcPath())
	if err != nil {
		return nil, fmt.Errorf("error reading %s: %v", AlixpuProcPath(), err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// The directory name is the PCI address, serving as the authoritative PCI source
		dirPCI := entry.Name()
		infoFile := filepath.Join(AlixpuProcPath(), dirPCI, "information")
		file, err := os.Open(infoFile)
		if err != nil {
			logger.Error(err, "failed to open ppu information file", "path", infoFile)
			continue
		}

		ppu, err := parsePpuFromProcFile(lineRegex, file, dirPCI)
		file.Close()
		if err != nil {
			logger.Error(err, "failed to parse ppu information file", "path", infoFile)
			continue
		}

		if ppu != nil {
			deviceList.Devices = append(deviceList.Devices, *ppu)
		}
	}

	return deviceList, nil
}

// parsePpuFromProcFile parses the information file content of a single PPU.
// dirPCI is the enclosing directory name (PCI address), used as a fallback when Bus Location is missing in the file.
func parsePpuFromProcFile(lineRegex *regexp.Regexp, r io.Reader, dirPCI string) (*specs.Device, error) {
	scanner := bufio.NewScanner(r)
	ppu := &specs.Device{
		Type: specs.DeviceTypePPU,
	}

	for scanner.Scan() {
		line := scanner.Text()
		matches := lineRegex.FindStringSubmatch(line)
		if len(matches) != 3 {
			continue
		}

		key := strings.TrimSpace(matches[1])
		value := strings.TrimSpace(matches[2])

		switch key {
		case "Model":
			ppu.Name = value
		case "PPU UUID":
			ppu.UUID = value
		case "Device Minor":
			minor, err := strconv.Atoi(value)
			if err != nil {
				return nil, fmt.Errorf("invalid minor number: %s", value)
			}
			// Minor records the device minor number; Id uses Minor as the baseline first.
			ppu.Minor = fmt.Sprintf("%d", minor)
			ppu.Id = specs.DeviceId(fmt.Sprintf("%d", minor))
		case "Bus Location":
			pci := specs.NewPCI(value)
			ppu.PCI = *pci
		case "PPU Excluded":
			// "Yes" means the PPU has been excluded (isolated) by the driver; mark it Skipped
			if strings.EqualFold(value, "Yes") {
				ppu.Skipped = 1
			}
		}
	}

	// When Bus Location is missing, fall back to the directory name as the PCI address
	if ppu.PCI.ToString() == "" {
		pci := specs.NewPCI(dirPCI)
		ppu.PCI = *pci
	}

	switch {
	case ppu.Id == "":
		return nil, fmt.Errorf("missing PPU device minor")
	case ppu.PCI.PciBus == "":
		return nil, fmt.Errorf("missing PPU bus location")
	}

	return ppu, nil
}

func IsBinaryRunning(binaryName string) (bool, error) {
	processes, err := ps.Processes()
	if err != nil {
		return false, err
	}

	for _, p := range processes {
		pid := p.Pid()
		exeLink := fmt.Sprintf("%v/%d/exe", ProcPath, pid)

		// Read the target path of the /proc/<pid>/exe symlink (without checking existence)
		exePath, err := os.Readlink(exeLink)
		if err != nil {
			continue // Skip the process if it cannot be read
		}

		// Extract the basename and match
		name := path.Base(exePath)
		if name == binaryName {
			return true, nil
		}
	}

	return false, nil
}

// hgmlFallbackLibDir is the image-bundled PPU (alixpu) management library directory.
// As the final fallback for hgml library loading, it is always tried after all primary search paths,
// ensuring node libraries win, and the image-bundled library is used automatically when the node has none.
const hgmlFallbackLibDir = "/opt/ppu/lib"

// hgmlDepsDir is the resolution directory for the PPU management library's private dependency (libuki.so),
// pointed to by the image ENV LD_LIBRARY_PATH. It is a var so tests can override it.
// Note: LD_LIBRARY_PATH is read once at process start as a directory list, but the loader only
// reads the files inside the directory at dlopen time; therefore writing/overwriting .so files there at runtime
// makes subsequent dlopen calls pick up the new files — this lets us implement "prefer node dependency libraries" in pure Go.
var hgmlDepsDir = "/opt/ppu/deps"

// hgmlDepLibNames is the whitelist of PPU private dependency libraries to sync from the node into hgmlDepsDir first.
// Strict whitelist: never includes system libraries like libc/libstdc++, to avoid polluting this process's runtime.
// Note: libhgml.so itself never goes into the deps directory (it is loaded by absolute path from hgmlFallbackLibDir).
var hgmlDepLibNames = []string{"libuki.so"}

// preferNodeHgmlDeps copies the PPU private dependency libraries already present on the node
// (libuki.so) into hgmlDepsDir before loading the hgml library, overriding the image-bundled fallback versions,
// so that the loaded libhgml.so (also node-first) resolves against the node's own dependency libraries,
// guaranteeing the management library and its dependencies are the matching set from the node.
// Only whitelisted files are copied; if the node lacks these libraries, nothing happens — never pollute.
func preferNodeHgmlDeps(logger logr.Logger, rootDirs []string) {
	for _, name := range hgmlDepLibNames {
		src := findFirstFile(rootDirs, name)
		if src == "" {
			// The node lacks this dependency library: the image-bundled fallback version will be used (if present).
			logger.Info("PPU dependency library source decided",
				"lib", name, "source", "image-builtin", "reason", "not found on node")
			continue
		}
		// Critical: .so files on the node are often symlinks (libhgml.so -> libhgml.so.x.y.z).
		// We must confirm src resolves to a real, non-empty, regular file before overriding the image fallback,
		// otherwise a dangling/invalid symlink would replace a working image-bundled library with a broken one.
		realSrc, ok := resolveUsableLib(src)
		if !ok {
			logger.Info("PPU dependency library source decided",
				"lib", name, "source", "image-builtin",
				"reason", "node file not usable (broken symlink / non-regular / empty)", "nodePath", src)
			continue
		}
		if err := os.MkdirAll(hgmlDepsDir, 0o755); err != nil {
			logger.Error(err, "failed to create hgml deps dir", "dir", hgmlDepsDir)
			return
		}
		dst := filepath.Join(hgmlDepsDir, name)
		if err := copyFile(realSrc, dst); err != nil {
			logger.Error(err, "failed to copy node ppu dependency lib, fallback to image-builtin",
				"lib", name, "src", realSrc, "dst", dst)
			continue
		}
		logger.Info("PPU dependency library source decided",
			"lib", name, "source", "node", "nodePath", src, "realPath", realSrc, "dst", dst)
	}
}

// resolveUsableLib validates and resolves a real, usable library file path.
// - Follows symlinks (os.Stat) to confirm the final target exists, is a regular file, and is non-empty;
// - Uses filepath.EvalSymlinks to get the dereferenced real path so the real content is copied.
// Any validation failure (dangling link, points to a directory, empty file) returns ok=false; the caller should skip and keep the image fallback.
func resolveUsableLib(path string) (string, bool) {
	// os.Stat follows symlinks; a dangling link returns an error
	fi, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 {
		return "", false
	}
	// Dereference the symlink to copy the real file content instead of the link itself
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		// If EvalSymlinks fails, fall back to the original path (os.Stat already confirmed it is readable)
		return path, true
	}
	return real, true
}

// findFirstFile recursively searches rootDirs in order for a file named name, returning the first match's full path.
func findFirstFile(rootDirs []string, name string) string {
	for _, dir := range rootDirs {
		found := ""
		filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if !info.IsDir() && info.Name() == name {
				found = p
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// copyFile copies src to dst (write to a temp file then atomically rename, avoiding dlopen of a half-written file).
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// hgmlInited marks whether the process-level hgml library has been loaded and initialized.
// Lifecycle constraints (single-instance, never-unload design):
//   - libhgml.so is dlopen'ed/hgmlInit'ed only once; once probing succeeds the library is fixed and reused for the process lifetime;
//   - Never Shutdown/dlclose at runtime, preventing in-flight cgo calls from use-after-free
//     that would corrupt Go process memory;
//   - Process exit is reclaimed by the kernel; no need to call hgmlShutdown.
var (
	hgmlInstanceMu sync.Mutex
	hgmlInited     bool
)

// HgmlInited returns whether the process-level hgml library has been initialized (false before InitHgmlLibs succeeds).
func HgmlInited() bool {
	hgmlInstanceMu.Lock()
	defer hgmlInstanceMu.Unlock()
	return hgmlInited
}

// hgmlInitAndProbe initializes hgml with the libhgml.so at the given path and probes once (gets the device count).
// hgmlInitAndProbeFn is a package-level variable so unit tests can stub it.
var hgmlInitAndProbeFn = func(logger logr.Logger, libPath string) error {
	hgml.LibraryName = libPath
	if ret := hgml.Init(); ret != hgml.Success {
		return fmt.Errorf("failed to init hgml: %v", hgml.ErrorString(ret))
	}

	count, ret := hgml.DeviceGetCount()
	if ret != hgml.Success {
		return fmt.Errorf("failed to get device count: %v", hgml.ErrorString(ret))
	}
	logger.Info("succeed to get ppu count with hgml library", "count", count, "library", libPath)
	return nil
}

func InitHgmlLibs(logger logr.Logger, rootDirs []string) error {
	// Reuse the process-level singleton if ready, guaranteeing libhgml.so is initialized only once.
	hgmlInstanceMu.Lock()
	if hgmlInited {
		hgmlInstanceMu.Unlock()
		return nil
	}
	hgmlInstanceMu.Unlock()

	init := func(libPath string) error {
		return hgmlInitAndProbeFn(logger, libPath)
	}

	// Before loading, override /opt/ppu/deps with the node's PPU private dependency libraries, implementing "node dependencies first".
	preferNodeHgmlDeps(logger, rootDirs)

	if os.Getenv("HGML_LIB_PATH") != "" {
		err := init(os.Getenv("HGML_LIB_PATH"))
		if err != nil {
			return err
		}
	}

	const libName = "libhgml.so"

	libs := collectLibPaths(rootDirs, hgmlFallbackLibDir, libName)
	if len(libs) == 0 {
		return fmt.Errorf("failed to find %s in %v (fallback: %s)", libName, rootDirs, hgmlFallbackLibDir)
	}

	logger.Info("succeed to find hgml library", "libs", len(libs))

	var initErr error
	for _, lib := range libs {
		err := init(lib)
		if err == nil {
			// Clearly mark whether the libhgml.so loaded this time came from the node or the image, to ease troubleshooting.
			source := "node"
			if filepath.Clean(filepath.Dir(lib)) == filepath.Clean(hgmlFallbackLibDir) {
				source = "image-builtin"
			}
			logger.Info("HGML library selected",
				"selectedLib", lib, "source", source, "imageFallbackDir", hgmlFallbackLibDir)
			hgmlInstanceMu.Lock()
			hgmlInited = true
			hgmlInstanceMu.Unlock()
			return nil
		} else {
			initErr = err
		}
	}

	return initErr
}

// collectLibPaths gathers all candidate libName paths with a guaranteed order:
// first libraries under the primary paths in rootDirs order, then libraries under fallbackDir appended last.
// fallbackDir (the image-bundled library directory) is always last, ensuring node libraries are tried first,
// falling back to the image-bundled library only after all primary-path libraries fail to initialize.
func collectLibPaths(rootDirs []string, fallbackDir string, libName string) []string {
	walkLibs := func(rootDir string) []string {
		found := []string{}
		filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // Ignore errors and keep searching
			}
			if !info.IsDir() && libName == info.Name() {
				found = append(found, path)
			}
			return nil
		})
		return found
	}

	libs := []string{}
	for _, rootDir := range rootDirs {
		libs = append(libs, walkLibs(rootDir)...)
	}
	// Hard guarantee: the image-bundled library directory is always appended last, regardless of primary path configuration.
	libs = append(libs, walkLibs(fallbackDir)...)
	return libs
}

func GetBootId() (string, error) {
	file := "/proc/sys/kernel/random/boot_id"
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("failed to read file %v: %v", file, err)
	}
	return strings.Trim(string(b), "\n"), nil
}

// IsProcessRunning checks if any process has a cmdline containing the given command pattern.
// It scans /host/proc to find a running process matching the command path or its basename.
func IsProcessRunning(command string) (bool, error) {
	procPath := "/host/proc"
	var isNumeric = func(s string) bool {
		if s == "" {
			return false
		}
		_, err := strconv.ParseInt(s, 10, 64)
		return err == nil
	}

	procDir, err := os.Open(procPath)
	if err != nil {
		return false, fmt.Errorf("failed to open /host/proc: %v", err)
	}
	defer procDir.Close()

	files, err := procDir.Readdirnames(0)
	if err != nil {
		return false, fmt.Errorf("failed to read /proc: %v", err)
	}

	for _, name := range files {
		if !isNumeric(name) {
			continue
		}

		cmdlinePath := filepath.Join(procPath, name, "cmdline")
		b, err := os.ReadFile(cmdlinePath)
		if err != nil {
			continue
		}
		cmdline := strings.ReplaceAll(string(b), "\x00", " ")
		c := strings.Split(cmdline, " ")
		if len(c) > 0 {
			if c[0] == command || c[0] == path.Base(command) {
				return true, nil
			}
		}
	}

	return false, nil
}
