// Copyright 2025 flytiger
// SPDX-License-Identifier: Apache-2.0

// Package hgml is a Go binding for the PPU management library libhgml.so.
// It loads libhgml.so directly via dlopen without any intermediate shim.
// libhgml.so depends on libuki.so, which it loads itself at runtime.
// The API follows management-library conventions (hgml symbol prefix);
// see the Return constants for return-code semantics.
//
// Symbols are resolved at runtime via dlopen + dlsym, and the native library
// is not linked at compile time, so the package builds and vets even on
// machines without PPU hardware or libraries.

package hgml

// Return is the return code of an hgml call.
type Return int32

const (
	// Success indicates the call succeeded.
	Success Return = 0
	// ErrorUninitialized indicates the management library is not initialized.
	ErrorUninitialized Return = 1
	// ErrorInvalidArgument indicates an invalid argument.
	ErrorInvalidArgument Return = 2
	// ErrorNotSupported indicates the operation is not supported.
	ErrorNotSupported Return = 3
	// ErrorNotFound indicates the device or instance was not found.
	ErrorNotFound Return = 6
	// ErrorInsufficientPower indicates insufficient device power.
	ErrorInsufficientPower Return = 8
	// ErrorCorruptedInforom indicates a corrupted device InfoROM.
	ErrorCorruptedInforom Return = 14
	// ErrorGpuIsLost indicates the device is lost.
	ErrorGpuIsLost Return = 15
	// ErrorResetRequired indicates the device requires a reset.
	ErrorResetRequired Return = 16
	// ErrorUnknown indicates an unknown error; Init also returns it when the library fails to load.
	ErrorUnknown Return = 999
)

// EnableState is an on/off state.
type EnableState uint32

const (
	FeatureDisabled EnableState = 0
	FeatureEnabled  EnableState = 1
)

// TemperatureSensors is the temperature sensor type.
type TemperatureSensors int32

const (
	TemperatureGpu TemperatureSensors = 0
)

// EccCounterType is the ECC counter type.
type EccCounterType int32

const (
	// VolatileEcc counts since the driver loaded.
	VolatileEcc EccCounterType = 0
	// AggregateEcc counts over the device lifetime.
	AggregateEcc EccCounterType = 1
)

// MemoryErrorType is the memory error type.
type MemoryErrorType int32

const (
	MemoryErrorTypeCorrected   MemoryErrorType = 0
	MemoryErrorTypeUncorrected MemoryErrorType = 1
)

// MemoryLocation is the memory location.
type MemoryLocation int32

const (
	MemoryLocationL1Cache      MemoryLocation = 0
	MemoryLocationL2Cache      MemoryLocation = 1
	MemoryLocationDram         MemoryLocation = 2
	MemoryLocationDeviceMemory MemoryLocation = 2
	MemoryLocationSram         MemoryLocation = 7
)

// Clocks event reason bitmask (the CurrentClocksEventReasons return value).
const (
	ClocksReasonHwSlowdown           uint64 = 8
	ClocksReasonHwThermalSlowdown    uint64 = 64
	ClocksReasonHwPowerBrakeSlowdown uint64 = 128
)

// FieldId identifies a field queried by DeviceGetFieldValues.
const (
	// FiDevIcnLinkThroughputRawTx is the ICN link TX throughput (incl. protocol overhead) in KiB.
	FiDevIcnLinkThroughputRawTx uint32 = 140
	// FiDevIcnLinkThroughputRawRx is the ICN link RX throughput (incl. protocol overhead) in KiB.
	FiDevIcnLinkThroughputRawRx uint32 = 141
)

// FieldValue mirrors the native fieldValue struct (40 bytes).
type FieldValue struct {
	FieldId     uint32
	ScopeId     uint32
	Timestamp   int64
	LatencyUsec int64
	ValueType   uint32
	Ret         uint32
	Value       [8]byte
}

// GpuFabricInfoV mirrors the native gpuFabricInfo v3 struct.
type GpuFabricInfoV struct {
	Version       uint32
	ClusterUuid   [16]uint8
	Status        int32
	CliqueId      uint32
	State         uint8
	HealthMask    uint32
	HealthSummary uint8
	_             [3]byte // alignment padding
}

// GpuFabricState is the fabric registration state.
const (
	GpuFabricStateNotSupported uint8 = 0
	GpuFabricStateNotStarted   uint8 = 1
	GpuFabricStateInProgress   uint8 = 2
	GpuFabricStateCompleted    uint8 = 3
)

// GpuFabricHealthSummary is the fabric health summary.
const (
	GpuFabricHealthSummaryNotSupported    uint8 = 0
	GpuFabricHealthSummaryHealthy         uint8 = 1
	GpuFabricHealthSummaryUnhealthy       uint8 = 2
	GpuFabricHealthSummaryLimitedCapacity uint8 = 3
)

// gpuFabricInfoV3VersionPart is the version component in the GpuFabricInfoV.Version encoding:
// Version = sizeof(v3 struct) | (3 << 24), matching the management library's STRUCT_VERSION macro.
// The sizeof component must be computed at runtime via unsafe.Sizeof (never hardcode it:
// struct alignment varies with fields, and a hardcoded size was rejected with a version
// mismatch (ret=25) during on-node verification).
const gpuFabricInfoV3VersionPart = 3 << 24
