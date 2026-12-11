// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

package framework

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/log"
	"github.com/flytiger-eco/node-problem-detector-for-sail/pkg/types"
	"github.com/flytiger-eco/node-problem-detector-for-sail/specs"
	"github.com/go-logr/logr"
)

type Checker interface {
	*checkerHandler
}

// IsSkipped reports whether the named checking item appears in skippedCheckingItems.
// Shared helper used by checker implementations to honour config-driven skipping.
func IsSkipped(name string, skippedCheckingItems []string) bool {
	for _, s := range skippedCheckingItems {
		if s == name {
			return true
		}
	}
	return false
}

type checkerHandler struct {

	// Enabled returns whether the checker is enabled.
	Enabled func() bool

	// Init initializes the checker with the provided handler and logger.
	Init func(handler *Handler, logger logr.Logger) error

	// Run executes the checker logic with the provided checking items, skipped items, device lists and acceptor.
	Run func([]*specs.CheckingItem, []string, map[specs.DeviceType]*specs.DeviceList, *Acceptor) *specs.Result

	// NormalizeCheckingItem normalizes the checking items after the check execution.
	NormalizeCheckingItem func([]*specs.CheckingItem) []*specs.CheckingItem

	// Close cleans up resources used by the checker.
	Close func()

	// AddCmdOptions adds command line options specific to this checker.
	AddCmdOptions func(*pflag.FlagSet)

	// ValidateCmdOptions validates the command line options for this checker.
	ValidateCmdOptions func() error
}

type CheckerEnabledInterface interface {
	Enabled() bool
}

type CheckerInitInterface interface {
	Init(*Handler, logr.Logger) error
}

type CheckerRunInterface interface {
	Run([]*specs.CheckingItem, []string, map[specs.DeviceType]*specs.DeviceList, *Acceptor) *specs.Result
}

type CheckerCloseInterface interface {
	Close()
}

type CheckerAddCmdOptionsInterface interface {
	AddCmdOptions(*pflag.FlagSet)
}

type CheckerValidateCmdOptionsInterface interface {
	ValidateCmdOptions() error
}

type CheckerNormalizeCheckingItemInterface interface {
	NormalizeCheckingItem([]*specs.CheckingItem) []*specs.CheckingItem
}

func setupCheckerHandler(t interface{}, h *checkerHandler) ([]string, error) {
	msgs := []string{}
	if diag, ok := t.(CheckerRunInterface); ok {
		h.Run = diag.Run
		msgs = append(msgs, "checker implements Run() Function")
	} else {
		h.Run = func([]*specs.CheckingItem, []string, map[specs.DeviceType]*specs.DeviceList, *Acceptor) *specs.Result {
			return nil
		}
	}

	if diag, ok := t.(CheckerInitInterface); ok {
		h.Init = diag.Init
		msgs = append(msgs, "checker implements Init() Function")
	} else {
		h.Init = func(*Handler, logr.Logger) error {
			return nil
		}
	}

	if diag, ok := t.(CheckerEnabledInterface); ok {
		h.Enabled = diag.Enabled
		msgs = append(msgs, "checker implements Enabled() Function")
	} else {
		h.Enabled = func() bool {
			return true
		}
	}

	if diag, ok := t.(CheckerAddCmdOptionsInterface); ok {
		h.AddCmdOptions = diag.AddCmdOptions
		msgs = append(msgs, "checker implements AddCmdOptions() Function")
	} else {
		h.AddCmdOptions = func(*pflag.FlagSet) {}
	}

	if diag, ok := t.(CheckerValidateCmdOptionsInterface); ok {
		h.ValidateCmdOptions = diag.ValidateCmdOptions
		msgs = append(msgs, "checker implements ValidateCmdOptions() Function")
	} else {
		h.ValidateCmdOptions = func() error {
			return nil
		}
	}

	if diag, ok := t.(CheckerCloseInterface); ok {
		h.Close = diag.Close
		msgs = append(msgs, "checker implements Close() Function")
	} else {
		h.Close = func() {}
	}
	if diag, ok := t.(CheckerNormalizeCheckingItemInterface); ok {
		h.NormalizeCheckingItem = diag.NormalizeCheckingItem
		msgs = append(msgs, "checker implements NormalizeCheckingItem() Function")
	} else {
		h.NormalizeCheckingItem = func(items []*specs.CheckingItem) []*specs.CheckingItem {
			return items
		}
	}
	return msgs, nil
}

type Acceptor struct {
	Data          any
	CheckingItems *CheckSummary
}

type CheckSummary struct {
	Succeeded []*specs.CheckingItem
	Failed    []*specs.CheckingItem
	Skipped   []*specs.CheckingItem
}

type Stub interface {
	Name() specs.CheckerName

	Enabled() bool

	Init(*Handler, string, ...Option) error

	RunAfters() []specs.CheckerName

	Run(map[specs.DeviceType]*specs.DeviceList, func([]*specs.CheckingItem, *Acceptor)) *specs.Result

	GetCheckInterval() uint64

	Close()

	AddCmdOptions(*cobra.Command)

	ValidateCmdOptions() error
}

type Option func(*stub) error

func WithCheckerName(name specs.CheckerName) Option {
	return func(d *stub) error {
		d.name = specs.CheckerName(name)
		return nil
	}
}

func WithMinCheckInterval(checkInterval uint64) Option {
	return func(d *stub) error {
		d.minCheckInterval = checkInterval
		return nil
	}
}

func WithRunAfters(names ...specs.CheckerName) Option {
	return func(d *stub) error {
		if len(names) != 0 {
			d.runAfters = names
		}
		return nil
	}
}

func WithDisabled() Option {
	return func(d *stub) error {
		d.disabled = true
		return nil
	}
}

type stub struct {
	handler          *Handler
	disabled         bool
	name             specs.CheckerName
	runAfters        []specs.CheckerName
	cmdRunAfters     []string
	checker          interface{}
	dh               *checkerHandler
	logger           logr.Logger
	msg              []string
	checkings        []*specs.CheckingItem
	checkInterval    uint64
	minCheckInterval uint64
	lock             *sync.Mutex
}

var _ Stub = &stub{}

func NewChecker(checker interface{}, m *Manager, options ...Option) error {
	d := &stub{
		dh:        &checkerHandler{},
		checker:   checker,
		runAfters: []specs.CheckerName{},
		lock:      new(sync.Mutex),
	}

	for _, option := range options {
		if err := option(d); err != nil {
			return fmt.Errorf("failed to init checker: %v", err)
		}
	}
	d.logger = log.GetLogger().WithValues("checker", d.name)
	msg, err := setupCheckerHandler(d.checker, d.dh)
	if err != nil {
		return fmt.Errorf("failed to setup checker: %v", err)
	}

	d.msg = msg
	m.register(d)
	return nil
}

func (d *stub) Name() specs.CheckerName {
	return d.name
}

func (d *stub) Enabled() bool {
	if d.disabled {
		return false
	}
	return d.dh.Enabled()
}

func (d *stub) GetCheckInterval() uint64 {
	if d.minCheckInterval != 0 && d.checkInterval < d.minCheckInterval {
		d.logger.Error(nil, "check interval must be at least the minimum value and use min value", "min", d.minCheckInterval, "current", d.checkInterval)
		d.checkInterval = d.minCheckInterval
	}
	return d.checkInterval
}

func (d *stub) Init(h *Handler, args string, options ...Option) error {
	d.handler = h
	for _, msg := range d.msg {
		d.logger.V(3).Info(msg)
	}
	for _, opt := range options {
		if err := opt(d); err != nil {
			return fmt.Errorf("failed to apply option to checker: %v", err)
		}
	}

	if d.disabled {
		return nil
	}

	return d.dh.Init(h, d.logger)
}

func (d *stub) RunAfters() []specs.CheckerName {
	if len(d.cmdRunAfters) != 0 {
		r := []specs.CheckerName{}
		for _, after := range d.cmdRunAfters {
			if after == "" {
				continue
			}
			r = append(r, specs.CheckerName(after))
		}
		return r
	}
	return d.runAfters
}

func (d *stub) Close() {
	if d.disabled {
		return
	}
	d.dh.Close()
}

func (d *stub) AddCmdOptions(c *cobra.Command) {
	if d.cmdRunAfters == nil {
		d.cmdRunAfters = []string{}
	}
	f := pflag.NewFlagSet(string(d.name), pflag.ExitOnError)
	d.dh.AddCmdOptions(f)
	f.StringSliceVar(&d.cmdRunAfters, "run-after", []string{}, "specify previous checkers of the current checkers")
	f.Uint64Var(&d.checkInterval, "check-interval", 150, "specify the checking interval seconds of current checker")
	f.SetNormalizeFunc(func(f *pflag.FlagSet, name string) pflag.NormalizedName {
		if strings.Contains(name, ".") {
			return pflag.NormalizedName(name)
		}
		newName := fmt.Sprintf("%v.%v", d.name, CmdOptionToCamelCase(name))
		return pflag.NormalizedName(newName)
	})
	c.Flags().AddFlagSet(f)
}

func (d *stub) ValidateCmdOptions() error {
	return d.dh.ValidateCmdOptions()
}

func (d *stub) Run(devices map[specs.DeviceType]*specs.DeviceList, updateReport func([]*specs.CheckingItem, *Acceptor)) *specs.Result {
	d.lock.Lock()
	defer d.lock.Unlock()
	if d.disabled {
		return &specs.Result{
			State: specs.Skipped,
		}
	}

	acceptor := &Acceptor{
		CheckingItems: &CheckSummary{
			Succeeded: []*specs.CheckingItem{},
			Failed:    []*specs.CheckingItem{},
			Skipped:   []*specs.CheckingItem{},
		},
	}

	checkings := []*specs.CheckingItem{}
	for _, item := range d.handler.totalCheckingItems {
		matched := false
		for _, name := range item.Checkers {
			if name == d.name {
				matched = true
				break
			}
		}
		if matched {
			cpy := item.Clone()
			cpy.Status.State = specs.CheckingItemStateSkipped
			checkings = append(checkings, cpy)
		}
	}

	skippedCheckingItemMap := map[string]bool{}
	for _, item := range d.handler.Config.SkippedCheckingItems {
		skippedCheckingItemMap[item] = true
	}

	for _, item := range checkings {
		d.updateCheckingItemConfig(item, d.handler.checkingItemConfig, skippedCheckingItemMap)
	}

	skipped := []string{}
	for name := range skippedCheckingItemMap {
		skipped = append(skipped, name)
	}

	for _, item := range checkings {
		if skippedCheckingItemMap[item.Name] {
			item.Disabled = true
		}
	}

	result := d.dh.Run(checkings, skipped, devices, acceptor)
	normalizedItems := d.normalize(checkings, skipped, acceptor)

	for _, no := range normalizedItems {
		if skippedCheckingItemMap[no.Name] {
			no.Disabled = true
		}
		d.updateCheckingItemConfig(no, d.handler.checkingItemConfig, map[string]bool{})
		if no.Disabled {
			no.Status.State = specs.CheckingItemStateSkipped
		}
	}

	updateReport(normalizedItems, acceptor)
	return result
}

func (d *stub) updateCheckingItemConfig(target *specs.CheckingItem, configs []*types.CheckItemConfig, skipped map[string]bool) {
	for _, config := range configs {
		if config.Name != target.Name {
			continue
		}

		target.Disabled = !config.Enabled
		if !config.Enabled {
			skipped[target.Name] = true
		}

		target.SuggestedActions.Notification.Conditions.Enabled = config.Actions.Condition.Enabled
		target.SuggestedActions.Notification.Events.Enabled = config.Actions.Notify.Enabled
		//target.SuggestedActions.IsolateDevicePolicy = config.Actions.IsolateDevices.Enabled
		if target.Args == nil {
			target.Args = map[string]string{}
		}

		for k, v := range config.Args {
			target.Args[k] = v
		}
	}
}

func (d *stub) normalize(total []*specs.CheckingItem, skipped []string, acceptor *Acceptor) []*specs.CheckingItem {
	if acceptor.CheckingItems == nil {
		acceptor.CheckingItems = &CheckSummary{}
	}
	var isExisted = func(name string, items []*specs.CheckingItem) bool {
		for _, item := range items {
			if item.Name == name {
				return true
			}
		}
		return false
	}

	var setupCheckingItemConfig = func(item *specs.CheckingItem) *specs.CheckingItem {
		if item.Status.DetectedAt == 0 {
			item.Status.DetectedAt = uint64(time.Now().Unix())
		}
		for _, itemConfig := range d.handler.checkingItemConfig {
			if itemConfig.Name == item.Name {
				item.SuggestedActions.Notification.Conditions.Enabled = itemConfig.Actions.Condition.Enabled
				item.SuggestedActions.Notification.Events.Enabled = itemConfig.Actions.Notify.Enabled
				//if !itemConfig.Actions.IsolateDevices.Enabled {
				//	item.SuggestedActions.IsolateDevicePolicy = specs.IsolateDevicePolicyNone
				//}
				break
			}
		}
		return item
	}

	skippedItems := map[string]bool{}
	for _, item := range skipped {
		skippedItems[item] = true
	}

	others := []*specs.CheckingItem{}
	for _, item := range total {
		if isExisted(item.Name, acceptor.CheckingItems.Succeeded) ||
			isExisted(item.Name, acceptor.CheckingItems.Failed) ||
			isExisted(item.Name, acceptor.CheckingItems.Skipped) ||
			skippedItems[item.Name] {
			continue
		}
		item.Status.State = specs.CheckingItemStateSucceeded
		others = append(others, item)
	}

	normalizedItems := []*specs.CheckingItem{}
	d.logger.V(9).Info("skipped checking items", "skipped", skippedItems)
	d.logger.V(9).Info("acceptor checking items", "acceptor", acceptor)
	d.logger.V(9).Info("others items", "others", others)

	if len(normalizedItems) == 0 {
		normalizedItems = []*specs.CheckingItem{}
		for _, item := range others {
			normalizedItems = append(normalizedItems, item.Clone())
		}
		for _, item := range acceptor.CheckingItems.Succeeded {
			normalizedItems = append(normalizedItems, item.Clone())
		}
		for _, item := range acceptor.CheckingItems.Failed {
			normalizedItems = append(normalizedItems, item.Clone())
		}
		for _, item := range acceptor.CheckingItems.Skipped {
			normalizedItems = append(normalizedItems, item.Clone())
		}
	}

	normalizedItems = MergeCheckingItems(normalizedItems, d.logger)

	normalizedItems = d.dh.NormalizeCheckingItem(normalizedItems)
	final := []*specs.CheckingItem{}
	for _, item := range normalizedItems {
		if skippedItems[item.Name] {
			continue
		}
		item = setupCheckingItemConfig(item)
		item.SuggestedActions.Notification.Complete()
		final = append(final, item)
	}

	d.logger.V(9).Info("normalized checking items", "items", final)
	return final
}

// MergeCheckingItems merges multiple CheckingItems: groups by Name, then merges items with the same Name
// 1. First group by CheckingItem name
// 2. Merge items with the same CheckingItem name: sort by DetectedAt first, then merge
// 3. Merge the second item's AffectedDevice and Data into the item with the smallest DetectedAt
// 4. Compute the ID for the merged item: hash (first 10 chars) over type, name, and affected devices (sorted)
func MergeCheckingItems(total []*specs.CheckingItem, logger logr.Logger) []*specs.CheckingItem {
	if len(total) == 0 {
		return []*specs.CheckingItem{}
	}
	// 1. Group by Name
	groups := make(map[string][]*specs.CheckingItem)
	for _, item := range total {
		if item == nil {
			continue
		}
		groups[item.Name] = append(groups[item.Name], item)
	}

	// 2. Process each group
	result := []*specs.CheckingItem{}
	for _, group := range groups {
		// 2.1 Sort by DetectedAt
		if len(group) > 1 {
			sort.Slice(group, func(i, j int) bool {
				return group[i].Status.DetectedAt < group[j].Status.DetectedAt
			})
		}

		// 2.2 Merge items within the group
		// Use DeepCopy to ensure the original data is never modified
		merged := group[0].Clone()

		for i := 1; i < len(group); i++ {
			// Merge AffectedDevices
			merged.Status.AffectedDevices = mergeAffectedDevices(
				merged.Status.AffectedDevices,
				group[i].Status.AffectedDevices,
				logger,
			)

			// Merge Data
			merged.Status.Data = mergeData(
				merged.Status.Data,
				group[i].Status.Data,
			)
		}

		// 2.3 Compute the new ID
		merged.Id = calculateID(merged)

		result = append(result, merged)
	}

	return result
}

// mergeAffectedDevices merges two AffectedDevice slices, deduplicating and sorting
// 1. Use a map to ensure device uniqueness
// 2. Sort by device type and ID to ensure hash computation consistency
func mergeAffectedDevices(existing, newDevices []specs.AffectedDevice, logger logr.Logger) []specs.AffectedDevice {
	// Create a map for deduplication
	deviceMap := make(map[specs.AffectedDevice]bool)

	// Add an existing device
	for _, device := range existing {
		deviceMap[device] = true
	}

	// Add a new device
	for _, device := range newDevices {
		deviceMap[device] = true
	}

	// Convert back to a slice
	result := []specs.AffectedDevice{}
	for device := range deviceMap {
		result = append(result, device)
	}

	// Sort to ensure hash consistency
	logger.V(3).Info("pre merge affected devices", "devices", result)
	if len(result) > 1 {
		sort.Slice(result, func(i, j int) bool {
			keyI := result[i].String()
			keyJ := result[j].String()
			return keyI < keyJ
		})
	}

	return result
}

// mergeData merges two map[string]any; on duplicate keys the value from newData wins
func mergeData(existing, newData map[string]any) map[string]any {
	if existing == nil {
		existing = make(map[string]any)
	}

	// Merge newData into existing
	for key, value := range newData {
		existing[key] = value
	}

	return existing
}

// calculateID computes a hash over Type, Name, AffectedDevices as the ID
// 1. Concatenate Type, Name and the sorted AffectedDevices
// 2. Compute the sha256 hash
// 3. Take the first 10 characters as the ID
func calculateID(item *specs.CheckingItem) specs.CheckingItemId {
	// Create a string containing Type, Name, and the sorted AffectedDevices
	var sb strings.Builder

	sb.WriteString(item.Type)
	sb.WriteString("|")
	sb.WriteString(item.Name)
	sb.WriteString("|")
	if item.Status.IncludeTimestampInID {
		sb.WriteString(fmt.Sprintf("%v", item.Status.DetectedAt))
		sb.WriteString("|")
	}
	if len(item.Status.AffectedDevices) > 1 {
		sort.Slice(item.Status.AffectedDevices, func(i, j int) bool {
			devI := item.Status.AffectedDevices[i]
			devJ := item.Status.AffectedDevices[j]
			return devI.ID < devJ.ID
		})
	}

	// Append the sorted AffectedDevices
	for _, device := range item.Status.AffectedDevices {
		sb.WriteString(string(device.Type))
		sb.WriteString(":")
		sb.WriteString(string(device.ID))
		sb.WriteString(",")
	}

	// Compute the hash
	hash := sha256.Sum256([]byte(sb.String()))
	hashStr := hex.EncodeToString(hash[:])

	// Take the first 10 characters
	if len(hashStr) > 10 {
		hashStr = hashStr[:10]
	}

	return specs.CheckingItemId(hashStr)
}

func CmdOptionToCamelCase(input string) string {
	// Remove the '--' prefix
	input = strings.TrimPrefix(input, "--")

	// Split the string by '-'
	parts := strings.Split(input, "-")

	if len(parts) == 1 {
		// Convert the first character to uppercase
		first := parts[0]
		if len(first) > 0 {
			firstRune := []rune(first)[0]
			firstRuneUpper := strings.ToUpper(string(firstRune))
			parts[0] = firstRuneUpper + first[1:]
		}
		return parts[0]
	}

	// Use cases.Title to process each part
	titleCase := cases.Title(language.English)
	for i, part := range parts {
		parts[i] = titleCase.String(part)
	}

	// Concatenate all parts into one string
	return strings.Join(parts, "")
}

// Compute the SHA-256 hash of the string
func CalculateSHA256Hash(input string) string {
	// Create a new SHA-256 hash object
	hasher := sha256.New()

	// Write the input string into the hash object
	hasher.Write([]byte(input))

	// Compute the hash value
	hashBytes := hasher.Sum(nil)

	// Convert the hash to a hex string
	hashString := hex.EncodeToString(hashBytes)

	return hashString[0:10]
}
